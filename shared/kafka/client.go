package kafka

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/segmentio/kafka-go"
)

type Client struct {
	brokers []string
}

type Producer struct {
	writer *kafka.Writer
}

func NewClient(brokers []string) *Client {
	return &Client{brokers: brokers}
}

func NewProducer(brokers []string, topic string) *Producer {
	w := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.Hash{},
		Async:        true,
		BatchSize:    1000,
		BatchTimeout: 10 * time.Millisecond,
		Compression:  kafka.Snappy,
		RequiredAcks: kafka.RequireOne,
		// Флаг позволяет брокеру создать топик по запросу метаданных (иначе первая
		// запись в несуществующий топик падает с Unknown Topic Or Partition и
		// сообщение теряется). Создание асинхронное: пока топик создаётся, записи
		// падают с временной ошибкой — Send ретраит такие ошибки (см. ниже).
		AllowAutoTopicCreation: true,
	}
	return &Producer{writer: w}
}

const (
	// drainIdleTimeout — сколько методы чтения ждут новое сообщение,
	// прежде чем считать топик вычитанным.
	drainIdleTimeout = 2 * time.Second

	// firstReadTimeout — окно ожидания ПЕРВОГО сообщения: на холодном брокере
	// ридер с новой группой может начать доставлять позже drainIdleTimeout
	// (бутстрап офсетов группы), и короткое окно заставило бы ReadAll вернуть
	// пусто при уже лежащих в топике сообщениях.
	firstReadTimeout = 10 * time.Second

	// drainMaxWait — сколько брокер держит пустой fetch (kafka-go MaxWait,
	// по умолчанию 10s). Для вычитывания держим маленьким: ctx прерывает
	// FetchMessage, но не уже идущее чтение с сокета, а Reader.Close ждёт
	// завершения горутин выборки — с дефолтными 10s вычитывание растягивается
	// на это время даже когда новых сообщений нет.
	drainMaxWait = 1 * time.Second

	// sendRetryInterval — пауза между попытками записи, пока брокер создаёт топик.
	sendRetryInterval = 200 * time.Millisecond
	// sendMaxRetries — максимум повторов записи при временных ошибках (итого ~3s).
	sendMaxRetries = 15

	// topicPollInterval — частота проверки наличия топика в метаданных брокера.
	topicPollInterval = 500 * time.Millisecond
	// topicWaitLogInterval — как часто сообщать, что ещё ждём топик (чтобы
	// ожидание на холодном брокере не выглядело зависанием без логов).
	topicWaitLogInterval = 5 * time.Second
)

// Send записывает сообщение в топик. Учти: продюсер асинхронный (Async: true),
// поэтому nil в ответ означает «сообщение помещено в буфер батча», а не гарантию
// доставки брокеру — ошибки доставки всплывают позже (в худшем случае — на Close).
//
// При первой записи в ещё не существующий топик брокер создаёт его асинхронно, и
// пока создание не завершится, запись падает с временной ошибкой (Unknown Topic
// Or Partition) — такие ошибки ретраим с небольшим бэкоффом, чтобы сообщение не терялось.
func (p *Producer) Send(ctx context.Context, key, value []byte) error {
	var err error
	for attempt := 0; ; attempt++ {
		err = p.writer.WriteMessages(ctx, kafka.Message{
			Key:   key,
			Value: value,
		})
		if err == nil {
			return nil
		}

		var kerr kafka.Error
		if !errors.As(err, &kerr) || !kerr.Temporary() || attempt >= sendMaxRetries {
			return fmt.Errorf("failed to write message to kafka: %w", err)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("failed to write message to kafka: %w", err)
		case <-time.After(sendRetryInterval):
		}
	}
}

func (p *Producer) Close() error {
	return p.writer.Close()
}

// Send записывает сообщение в указанный топик и подтверждает доставку брокеру:
// продюсер создаётся на вызов и закрывается после записи — асинхронный Writer
// флашится при Close, и ошибки доставки всплывают именно там.
func (c *Client) Send(ctx context.Context, topic string, key, value []byte) error {
	p := NewProducer(c.brokers, topic)
	if err := p.Send(ctx, key, value); err != nil {
		_ = p.Close()
		return err
	}
	return p.Close()
}

// drainMessages вычитывает сообщения через fetch, пока drainIdleTimeout не
// наступит без нового сообщения; первое сообщение ждём до firstReadTimeout
// (холодный бутстрап группы на холодном брокере). fetch — либо ReadMessage
// (коммитит офсеты consumer-группы), либо FetchMessage (чтение без коммита).
func drainMessages(ctx context.Context, fetch func(context.Context) (kafka.Message, error)) ([]kafka.Message, error) {
	var msgs []kafka.Message
	readTimeout := firstReadTimeout
	for {
		readCtx, cancel := context.WithTimeout(ctx, readTimeout)
		msg, err := fetch(readCtx)
		cancel()

		// kafka-go заворачивает таймауты выборки («fetching message: ...»), поэтому
		// сравнение через == небезопасно: иначе на таймауте собирались бы сообщения
		// выбрасывались и функция возвращала ошибку вместо результата.
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read message: %w", err)
		}
		msgs = append(msgs, msg)
		readTimeout = drainIdleTimeout
	}
	return msgs, nil
}

// ReadAll вычитывает все доступные сейчас сообщения топика для consumer-группы,
// коммитя офсеты по мере чтения (at-most-once на группу).
func (c *Client) ReadAll(ctx context.Context, topic, group string) ([]kafka.Message, error) {
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     c.brokers,
		GroupID:     group,
		Topic:       topic,
		StartOffset: kafka.FirstOffset,
		MaxWait:     drainMaxWait,
	})
	defer r.Close()
	return drainMessages(ctx, r.ReadMessage)
}

// ReadUnreadWithoutMark читает ещё не прочитанные сообщения указанной
// consumer-группы и НЕ коммитит офсеты: следующий вызов вернёт те же
// сообщения. В отличие от ReadAllWithoutMark (смотрит топик с начала и без
// группы), учитывает прогресс именно этой группы.
func (c *Client) ReadUnreadWithoutMark(ctx context.Context, topic, group string) ([]kafka.Message, error) {
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     c.brokers,
		GroupID:     group,
		Topic:       topic,
		StartOffset: kafka.FirstOffset,
		MaxWait:     drainMaxWait,
	})
	defer r.Close()
	return drainMessages(ctx, r.FetchMessage)
}

// ReadAllWithoutMark читает все сообщения топика с начала и НЕ коммитит офсеты:
// следующий вызов перечитает те же сообщения. Подходит для «просмотра» без
// потребления. GroupID здесь не используется: без коммитов группа бессмысленна.
func (c *Client) ReadAllWithoutMark(ctx context.Context, topic string) ([]kafka.Message, error) {
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     c.brokers,
		Topic:       topic,
		StartOffset: kafka.FirstOffset,
		MaxWait:     drainMaxWait,
	})
	defer r.Close()
	return drainMessages(ctx, r.FetchMessage)
}

// topicReady проверяет, что топик присутствует в метаданных брокера и имеет
// партиции. Опрашиваем всех брокеров по очереди: достаточно одного ответа.
func (c *Client) topicReady(ctx context.Context, topic string) error {
	var lastErr error
	for _, broker := range c.brokers {
		conn, err := kafka.DialContext(ctx, "tcp", broker)
		if err != nil {
			if lastErr == nil {
				lastErr = err
			}
			continue
		}
		partitions, err := conn.ReadPartitions(topic)
		conn.Close()
		if err != nil {
			if lastErr == nil {
				lastErr = err
			}
			continue
		}
		if len(partitions) == 0 {
			if lastErr == nil {
				lastErr = fmt.Errorf("topic %q has no partitions", topic)
			}
			continue
		}
		return nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no kafka brokers configured")
	}
	return lastErr
}

// waitForTopic ждёт появления топика в метаданных брокера.
//
// Consumer-группа, которая успела сделать JoinGroup по несуществующему топику,
// получает пустой assignment без ошибки; создание топика позже не вызывает
// ребаланс, и ридер молча висит на FetchMessage до перезапуска
// (segmentio/kafka-go#800, #1314, #1414). Топик обычно создаётся асинхронно
// продюсером при первой записи, поэтому консюмер должен дождаться топика до
// вступления в группу, а не после.
func (c *Client) waitForTopic(ctx context.Context, topic string) error {
	var lastLog time.Time
	for {
		err := c.topicReady(ctx, topic)
		if err == nil {
			log.Printf("kafka: topic %q is ready in broker metadata", topic)
			return nil
		}
		if time.Since(lastLog) >= topicWaitLogInterval {
			log.Printf("kafka: waiting for topic %q: %v", topic, err)
			lastLog = time.Now()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(topicPollInterval):
		}
	}
}

// ListenAndExecute циклически читает сообщения топика и передаёт каждое handler'у.
// Офсет коммитится только после успешного возврата handler'а (at-least-once):
// при ошибке handler'а сообщение не коммитится и будет перечитано после перезапуска.
// Изоляцию ошибок (retry/skip/DLQ) обеспечивает обёртка над handler'ом — при
// ошибке луп возвращает управление, а решение о перезапуске принимает вызывающий.
func (c *Client) ListenAndExecute(ctx context.Context, topic, group string, handler func(kafka.Message) error) error {
	if err := c.waitForTopic(ctx, topic); err != nil {
		return err
	}

	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     c.brokers,
		GroupID:     group,
		Topic:       topic,
		StartOffset: kafka.FirstOffset,
		MaxBytes:    10_000_000,
		// MinBytes намеренно не задан (по умолчанию 1): с MinBytes: 10e3 и без
		// MaxWaitTime консьюмер захлёбывается на разреженных топиках — мелкие
		// сообщения не доставляются, пока не накопится 10KB.
		//
		// Logger/ErrorLogger обязательны: без них служебные сообщения kafka-go
		// («received empty assignments for group», ошибки JoinGroup) уходят в никуда,
		// и зависший консюмер выглядит как живой с чистым логом.
		Logger:      kafka.LoggerFunc(log.Printf),
		ErrorLogger: kafka.LoggerFunc(log.Printf),
	})
	defer r.Close()

	for {
		msg, err := r.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("kafka consumer error: %w", err)
		}

		if err := handler(msg); err != nil {
			return fmt.Errorf("handler error: %w", err)
		}
		if err := r.CommitMessages(ctx, msg); err != nil {
			return fmt.Errorf("failed to commit message: %w", err)
		}
	}
}
