package integration

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	shkafka "project/shared/kafka"

	kafkago "github.com/segmentio/kafka-go"
)

// TestKafkaClient проверяет kafka-клиент против живого брокера. Топики намеренно
// НЕ создаются заранее: первая запись в новый топик — одна из проверок
// (AllowAutoTopicCreation + ретрай временных ошибок в Send).
func TestKafkaClient(t *testing.T) {
	brokers := strings.Split(envOrSkip(t, "TEST_KAFKA_BROKERS"), ",")
	fresh := func(prefix string) string {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}

	t.Run("first_write_to_new_topic", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		topic := fresh("zz-itest-fresh")
		p := shkafka.NewProducer(brokers, topic)
		if err := p.Send(ctx, []byte("k"), []byte("first-ever")); err != nil {
			t.Fatalf("первая запись в новый топик упала: %v", firstLine(err.Error()))
		}
		if err := p.Close(); err != nil {
			t.Fatalf("Close (async-доставка не прошла): %v", err)
		}
		t.Logf("PASS первая запись в совсем новый топик %q: без ошибки (AllowAutoTopicCreation + ретрай)", topic)

		c := shkafka.NewClient(brokers)
		msgs, err := c.ReadAllWithoutMark(ctx, topic)
		if err != nil {
			t.Fatalf("ReadAllWithoutMark: %v", err)
		}
		if len(msgs) != 1 || string(msgs[0].Value) != "first-ever" {
			t.Errorf("msgs = %d, want 1 [first-ever]", len(msgs))
		}
		t.Logf("PASS доставка подтверждена: топик автосоздан, сообщение читается (%d)", len(msgs))
	})

	t.Run("readall_returns_messages", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		topic := fresh("zz-itest-all")
		p := shkafka.NewProducer(brokers, topic)
		for i := 0; i < 3; i++ {
			if err := p.Send(ctx, []byte(fmt.Sprintf("k%d", i)), []byte(fmt.Sprintf("v%d", i))); err != nil {
				t.Fatalf("send %d: %v", i, err)
			}
		}
		if err := p.Close(); err != nil {
			t.Fatalf("Close (async-доставка сообщений не прошла): %v", err)
		}

		c := shkafka.NewClient(brokers)
		msgs, err := c.ReadAll(ctx, topic, fresh("grp-itest-all"))
		if err != nil {
			t.Fatalf("ReadAll при наличии сообщений вернул ошибку: %v", firstLine(err.Error()))
		}
		if len(msgs) != 3 {
			t.Errorf("ReadAll got %d msgs, want 3", len(msgs))
		}
		t.Logf("PASS ReadAll(с сообщениями): %d msgs, err=nil (старый баг: 0 + ошибка таймаута)", len(msgs))

		// детерминированная проверка коммита офсетов: одна группа дважды
		g := fresh("grp-itest-once")
		m1, e1 := c.ReadAll(ctx, topic, g)
		m2, e2 := c.ReadAll(ctx, topic, g)
		if e1 != nil || len(m1) != 3 {
			t.Errorf("ReadAll call1: %d msgs err=%v, want 3 nil", len(m1), e1)
		}
		if e2 != nil || len(m2) != 0 {
			t.Errorf("ReadAll call2 (офсеты закоммичены): %d msgs err=%v, want 0 nil", len(m2), e2)
		}
		t.Logf("PASS ReadAll group-семантика: call1=3, call2=%d (закоммичено, чистый выход)", len(m2))
	})

	t.Run("readallwithoutmark_rereads", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		topic := fresh("zz-itest-ram")
		p := shkafka.NewProducer(brokers, topic)
		p.Send(ctx, []byte("k1"), []byte("v1"))
		if err := p.Close(); err != nil {
			t.Fatalf("Close (async-доставка сообщений не прошла): %v", err)
		}

		c := shkafka.NewClient(brokers)
		m1, e1 := c.ReadAllWithoutMark(ctx, topic)
		m2, e2 := c.ReadAllWithoutMark(ctx, topic)
		if e1 != nil || len(m1) != 1 {
			t.Errorf("call1: %d msgs err=%v, want 1 nil", len(m1), e1)
		}
		if e2 != nil || len(m2) != 1 {
			t.Errorf("call2: %d msgs err=%v, want 1 nil (перечитывает, без коммитов)", len(m2), e2)
		}
		t.Logf("PASS ReadAllWithoutMark: call1=%d call2=%d (перечитывает, сигнатура без group)", len(m1), len(m2))
	})

	t.Run("readunreadwithoutmark_group_semantics", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		topic := fresh("zz-itest-ruwm")
		p := shkafka.NewProducer(brokers, topic)
		for i := 0; i < 2; i++ {
			p.Send(ctx, []byte("k"), []byte(fmt.Sprintf("v%d", i)))
		}
		if err := p.Close(); err != nil {
			t.Fatalf("Close (async-доставка сообщений не прошла): %v", err)
		}

		c := shkafka.NewClient(brokers)
		g := fresh("grp-itest-ruwm")
		m1, e1 := c.ReadUnreadWithoutMark(ctx, topic, g)
		m2, e2 := c.ReadUnreadWithoutMark(ctx, topic, g)
		if e1 != nil || len(m1) != 2 {
			t.Errorf("call1: %d msgs err=%v, want 2 nil", len(m1), e1)
		}
		if e2 != nil || len(m2) != 2 {
			t.Errorf("call2 (офсеты не закоммичены): %d msgs err=%v, want 2 nil", len(m2), e2)
		}
		t.Logf("PASS ReadUnreadWithoutMark: перечитывает без коммита (%d, %d)", len(m1), len(m2))

		// группа всё ещё «не прочитала»: ReadAll отдаёт те же 2 сообщения и коммитит
		m3, e3 := c.ReadAll(ctx, topic, g)
		m4, e4 := c.ReadAll(ctx, topic, g)
		if e3 != nil || len(m3) != 2 {
			t.Errorf("ReadAll после no-mark: %d msgs err=%v, want 2 nil", len(m3), e3)
		}
		if e4 != nil || len(m4) != 0 {
			t.Errorf("ReadAll после коммита: %d msgs err=%v, want 0 nil", len(m4), e4)
		}
		t.Logf("PASS group-семантика: no-mark не сдвинул офсеты, ReadAll вычитал группу (%d→%d)", len(m3), len(m4))
	})

	t.Run("listen_small_messages_delivered", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		topic := fresh("zz-itest-listen")
		p := shkafka.NewProducer(brokers, topic)
		for i := 0; i < 3; i++ {
			p.Send(ctx, []byte("k"), []byte("tiny"))
		}
		if err := p.Close(); err != nil {
			t.Fatalf("Close (async-доставка сообщений не прошла): %v", err)
		}

		c := shkafka.NewClient(brokers)
		lctx, lcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer lcancel()
		var count atomic.Int64
		go func() {
			_ = c.ListenAndExecute(lctx, topic, fresh("grp-itest-listen"), func(msg kafkago.Message) error {
				count.Add(1)
				return nil
			})
		}()
		<-lctx.Done()
		time.Sleep(500 * time.Millisecond)
		if n := count.Load(); n < 3 {
			t.Errorf("ListenAndExecute доставил %d мелких сообщений за 10s, want >=3 (захлёб MinBytes?)", n)
		} else {
			t.Logf("PASS ListenAndExecute(мелкие сообщения): %d доставлено за 10s (старый баг: 0 за 8s)", n)
		}
	})

	t.Run("listen_handler_error_redelivery", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		topic := fresh("zz-itest-herr")
		p := shkafka.NewProducer(brokers, topic)
		p.Send(ctx, []byte("k1"), []byte("msg-1"))
		p.Send(ctx, []byte("k2"), []byte("msg-2"))
		if err := p.Close(); err != nil {
			t.Fatalf("Close (async-доставка сообщений не прошла): %v", err)
		}

		c := shkafka.NewClient(brokers)
		group := fresh("grp-itest-herr")

		// вызов 1: handler падает на первом сообщении -> луп возвращает ошибку, офсет НЕ коммитится
		hctx1, hcancel1 := context.WithTimeout(context.Background(), 20*time.Second)
		defer hcancel1()
		var count1 atomic.Int64
		err1 := c.ListenAndExecute(hctx1, topic, group, func(msg kafkago.Message) error {
			count1.Add(1)
			return fmt.Errorf("synthetic handler error")
		})
		if err1 == nil || !strings.Contains(err1.Error(), "handler error") {
			t.Errorf("call1 err = %v, want handler error", err1)
		}
		if count1.Load() != 1 {
			t.Errorf("call1 handler runs = %d, want 1", count1.Load())
		}
		t.Logf("PASS call1: луп остановился на ошибке handler'а: %v", firstLine(fmt.Sprint(err1)))

		// вызов 2: та же группа -> упавшее сообщение должно быть ПЕРЕЧИТАНО (at-least-once)
		hctx2, hcancel2 := context.WithTimeout(context.Background(), 20*time.Second)
		defer hcancel2()
		var count2 atomic.Int64
		err2 := c.ListenAndExecute(hctx2, topic, group, func(msg kafkago.Message) error {
			if count2.Add(1) == 2 {
				return fmt.Errorf("stop-after-two") // синтел: оба сообщения обработаны
			}
			return nil
		})
		if err2 == nil || !strings.Contains(err2.Error(), "stop-after-two") {
			t.Errorf("call2 err = %v, want sentinel handler error", err2)
		}
		if count2.Load() != 2 {
			t.Errorf("call2 processed %d msgs, want 2 (упавшее msg-1 перечитано + msg-2)", count2.Load())
		}
		t.Logf("PASS call2: redelivery работает — обработано %d msgs (упавшее сообщение перечитано, затем закоммичено)", count2.Load())
	})

	t.Run("nil_key_still_accepted", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		topic := fresh("zz-itest-nil")
		p := shkafka.NewProducer(brokers, topic)
		if err := p.Send(ctx, nil, []byte("no-key")); err != nil {
			t.Errorf("Send(nil key): %v", err)
		} else {
			t.Logf("PASS nil-ключ принят (Hash-баллансер)")
		}
		if err := p.Close(); err != nil {
			t.Fatalf("Close (async-доставка сообщений не прошла): %v", err)
		}
	})
}
