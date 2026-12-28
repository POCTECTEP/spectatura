package integration

import (
	"context"
	"os"
	"reflect"
	"sort"
	"testing"
	"time"

	shredis "project/shared/redis"
)

// TestRedisFunctions покрывает shared/redis/functions.go: строки, множества,
// хэши, JSON, счётчики и KEYS. FlushAll намеренно не покрыт — операция
// деструктивна для общей тестовой базы.
func TestRedisFunctions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	addr := envOrSkip(t, "TEST_REDIS_ADDR")
	pass := os.Getenv("TEST_REDIS_PASSWORD")

	c, err := shredis.NewClient(ctx, addr, pass)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { c.Close() })

	const prefix = "zz:integration:fn:"

	t.Run("string", func(t *testing.T) {
		key := prefix + "str"
		missing := key + ":missing"
		t.Cleanup(func() { c.Delete(ctx, key); c.Delete(ctx, missing) })

		if err := c.Set(ctx, key, "value"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if v, err := c.Get(ctx, key); err != nil || v != "value" {
			t.Errorf("Get = %q err=%v, want value", v, err)
		}
		if v, err := c.Get(ctx, missing); err != nil || v != "" {
			t.Errorf("Get missing = %q err=%v, want empty string and nil error", v, err)
		}
		if ok, err := c.Exists(ctx, key); err != nil || !ok {
			t.Errorf("Exists = %v err=%v, want true", ok, err)
		}
		if ok, err := c.Exists(ctx, missing); err != nil || ok {
			t.Errorf("Exists missing = %v err=%v, want false", ok, err)
		}
		if ok, err := c.Expire(ctx, key, time.Minute); err != nil || !ok {
			t.Errorf("Expire = %v err=%v, want true", ok, err)
		}
		if ok, err := c.Expire(ctx, missing, time.Minute); err != nil || ok {
			t.Errorf("Expire missing = %v err=%v, want false", ok, err)
		}
		if err := c.Delete(ctx, key); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if err := c.Set(ctx, key, "x"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if err := c.Invalidate(ctx, key); err != nil {
			t.Fatalf("Invalidate: %v", err)
		}
		if ok, err := c.Exists(ctx, key); err != nil || ok {
			t.Errorf("Exists after Invalidate = %v err=%v, want false", ok, err)
		}
	})

	t.Run("set", func(t *testing.T) {
		key := prefix + "set"
		empty := prefix + "set:empty"
		t.Cleanup(func() { c.Delete(ctx, key); c.Delete(ctx, empty) })

		if err := c.CreateSet(ctx, key, []string{"a", "b", "c"}); err != nil {
			t.Fatalf("CreateSet: %v", err)
		}
		if n, err := c.CountSet(ctx, key); err != nil || n != 3 {
			t.Errorf("CountSet = %d err=%v, want 3", n, err)
		}
		if ok, err := c.IsInSet(ctx, key, "a"); err != nil || !ok {
			t.Errorf("IsInSet(a) = %v err=%v, want true", ok, err)
		}
		if ok, err := c.IsInSet(ctx, key, "z"); err != nil || ok {
			t.Errorf("IsInSet(z) = %v err=%v, want false", ok, err)
		}

		if err := c.CreateSet(ctx, empty, nil); err != nil {
			t.Fatalf("CreateSet empty: %v", err)
		}
		if ok, err := c.Exists(ctx, empty); err != nil || ok {
			t.Errorf("empty CreateSet must be a no-op: exists=%v err=%v", ok, err)
		}

		if err := c.AddToSet(ctx, key, "d"); err != nil {
			t.Fatalf("AddToSet: %v", err)
		}
		if err := c.AddToSet(ctx, key); err != nil {
			t.Fatalf("AddToSet no values: %v", err)
		}
		if n, err := c.CountSet(ctx, key); err != nil || n != 4 {
			t.Errorf("CountSet after Add = %d err=%v, want 4", n, err)
		}

		if err := c.RemoveFromSet(ctx, key, "a"); err != nil {
			t.Fatalf("RemoveFromSet: %v", err)
		}
		if err := c.RemoveFromSet(ctx, key); err != nil {
			t.Fatalf("RemoveFromSet no values: %v", err)
		}
		if ok, err := c.IsInSet(ctx, key, "a"); err != nil || ok {
			t.Errorf("IsInSet(a) after remove = %v err=%v, want false", ok, err)
		}

		members, err := c.GetSet(ctx, key)
		sort.Strings(members)
		if err != nil || !reflect.DeepEqual(members, []string{"b", "c", "d"}) {
			t.Errorf("GetSet = %v err=%v, want [b c d]", members, err)
		}

		if err := c.ResetSet(ctx, key, []string{"x"}); err != nil {
			t.Fatalf("ResetSet: %v", err)
		}
		members, err = c.GetSet(ctx, key)
		if err != nil || !reflect.DeepEqual(members, []string{"x"}) {
			t.Errorf("GetSet after Reset = %v err=%v, want [x]", members, err)
		}

		if err := c.ResetSet(ctx, key, nil); err != nil {
			t.Fatalf("ResetSet empty: %v", err)
		}
		if ok, err := c.Exists(ctx, key); err != nil || ok {
			t.Errorf("ResetSet with empty values must delete the key: exists=%v err=%v", ok, err)
		}
	})

	t.Run("dict", func(t *testing.T) {
		key := prefix + "dict"
		empty := prefix + "dict:empty"
		t.Cleanup(func() { c.Delete(ctx, key); c.Delete(ctx, empty) })

		if err := c.CreateDict(ctx, key, map[string]string{"f1": "v1", "f2": "v2"}); err != nil {
			t.Fatalf("CreateDict: %v", err)
		}
		if n, err := c.CountDict(ctx, key); err != nil || n != 2 {
			t.Errorf("CountDict = %d err=%v, want 2", n, err)
		}
		got, err := c.GetDict(ctx, key)
		if err != nil || !reflect.DeepEqual(got, map[string]string{"f1": "v1", "f2": "v2"}) {
			t.Errorf("GetDict = %v err=%v, want map[f1:v1 f2:v2]", got, err)
		}
		if v, err := c.GetDictField(ctx, key, "f1"); err != nil || v != "v1" {
			t.Errorf("GetDictField(f1) = %q err=%v, want v1", v, err)
		}
		if v, err := c.GetDictField(ctx, key, "nofield"); err != nil || v != "" {
			t.Errorf("GetDictField missing = %q err=%v, want empty string", v, err)
		}

		if err := c.CreateDict(ctx, empty, map[string]string{}); err != nil {
			t.Fatalf("CreateDict empty: %v", err)
		}
		if ok, err := c.Exists(ctx, empty); err != nil || ok {
			t.Errorf("empty CreateDict must be a no-op: exists=%v err=%v", ok, err)
		}

		got, err = c.GetDict(ctx, prefix+"dict:nosuchkey")
		if err != nil || len(got) != 0 {
			t.Errorf("GetDict missing = %v err=%v, want empty map", got, err)
		}

		if err := c.SetDictField(ctx, key, "f1", "over"); err != nil {
			t.Fatalf("SetDictField: %v", err)
		}
		if err := c.SetDictField(ctx, key, "f3", "v3"); err != nil {
			t.Fatalf("SetDictField new: %v", err)
		}
		if v, err := c.GetDictField(ctx, key, "f1"); err != nil || v != "over" {
			t.Errorf("GetDictField(f1) = %q err=%v, want over", v, err)
		}
		if n, err := c.CountDict(ctx, key); err != nil || n != 3 {
			t.Errorf("CountDict = %d err=%v, want 3", n, err)
		}

		if err := c.DeleteDictField(ctx, key, "f2"); err != nil {
			t.Fatalf("DeleteDictField: %v", err)
		}
		if n, err := c.CountDict(ctx, key); err != nil || n != 2 {
			t.Errorf("CountDict after delete = %d err=%v, want 2", n, err)
		}

		if err := c.ResetDict(ctx, key, map[string]string{"only": "1"}); err != nil {
			t.Fatalf("ResetDict: %v", err)
		}
		got, err = c.GetDict(ctx, key)
		if err != nil || !reflect.DeepEqual(got, map[string]string{"only": "1"}) {
			t.Errorf("GetDict after Reset = %v err=%v, want map[only:1]", got, err)
		}
	})

	t.Run("json", func(t *testing.T) {
		key := prefix + "json"
		raw := prefix + "json:raw"
		withttl := prefix + "json:ttl"
		missing := prefix + "json:missing"
		t.Cleanup(func() {
			for _, k := range []string{key, raw, withttl, missing} {
				c.Delete(ctx, k)
			}
		})

		obj := map[string]any{"name": "test", "count": 5}
		if err := c.SetJSON(ctx, key, obj, 0); err != nil {
			t.Fatalf("SetJSON: %v", err)
		}
		got, err := c.GetJSON(ctx, key)
		want := map[string]any{"name": "test", "count": float64(5)}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("GetJSON = %v (%T) err=%v, want %v", got, got, err, want)
		}

		got, err = c.GetJSON(ctx, missing)
		if err != nil || got != nil {
			t.Errorf("GetJSON missing = %v err=%v, want nil nil", got, err)
		}

		if err := c.Set(ctx, raw, "not-json{{"); err != nil {
			t.Fatalf("Set raw: %v", err)
		}
		got, err = c.GetJSON(ctx, raw)
		if err != nil || got != "not-json{{" {
			t.Errorf("GetJSON non-json = %v err=%v, want raw string fallback", got, err)
		}

		if err := c.SetJSON(ctx, withttl, obj, time.Minute); err != nil {
			t.Fatalf("SetJSON ttl: %v", err)
		}
		ttl, err := c.RDB.TTL(ctx, withttl).Result()
		if err != nil || ttl <= 0 {
			t.Errorf("TTL after SetJSON = %v err=%v, want > 0", ttl, err)
		}

		if v, err := c.GetJSONField(ctx, key, "name"); err != nil || v != "test" {
			t.Errorf("GetJSONField(name) = %v err=%v, want test", v, err)
		}
		if v, err := c.GetJSONField(ctx, key, "nofield"); err != nil || v != nil {
			t.Errorf("GetJSONField missing = %v err=%v, want nil", v, err)
		}
		if v, err := c.GetJSONField(ctx, raw, "any"); err != nil || v != nil {
			t.Errorf("GetJSONField on non-object = %v err=%v, want nil", v, err)
		}

		ok, err := c.UpdateJSONField(ctx, key, "b", 2)
		if err != nil || !ok {
			t.Fatalf("UpdateJSONField flat = %v err=%v, want true", ok, err)
		}
		ok, err = c.UpdateJSONField(ctx, key, "settings.theme", "dark")
		if err != nil || !ok {
			t.Fatalf("UpdateJSONField dotted = %v err=%v, want true", ok, err)
		}
		got, err = c.GetJSON(ctx, key)
		if err != nil {
			t.Fatalf("GetJSON: %v", err)
		}
		dict := got.(map[string]any)
		if dict["b"] != float64(2) {
			t.Errorf("field b = %v (%T), want 2", dict["b"], dict["b"])
		}
		settings, ok := dict["settings"].(map[string]any)
		if !ok || settings["theme"] != "dark" {
			t.Errorf("settings.theme = %v (%T), want dark via nested map", dict["settings"], dict["settings"])
		}

		ok, err = c.UpdateJSONField(ctx, missing, "field", 1)
		if err != nil || ok {
			t.Errorf("UpdateJSONField missing = %v err=%v, want false", ok, err)
		}
		ok, err = c.UpdateJSONField(ctx, raw, "field", 1)
		if err != nil || ok {
			t.Errorf("UpdateJSONField non-object = %v err=%v, want false", ok, err)
		}

		if err := c.SetJSON(ctx, withttl, map[string]any{"a": 1}, 2*time.Minute); err != nil {
			t.Fatalf("SetJSON ttl2: %v", err)
		}
		ok, err = c.UpdateJSONField(ctx, withttl, "b", 2)
		if err != nil || !ok {
			t.Fatalf("UpdateJSONField with ttl = %v err=%v, want true", ok, err)
		}
		ttl, err = c.RDB.TTL(ctx, withttl).Result()
		if err != nil || ttl <= 0 || ttl > 2*time.Minute {
			t.Errorf("TTL after UpdateJSONField = %v err=%v, want preserved (0, 2m]", ttl, err)
		}

		if err := c.ResetJSON(ctx, key, map[string]any{"reset": true}, 0); err != nil {
			t.Fatalf("ResetJSON: %v", err)
		}
		got, err = c.GetJSON(ctx, key)
		if err != nil || !reflect.DeepEqual(got, map[string]any{"reset": true}) {
			t.Errorf("GetJSON after Reset = %v err=%v, want {reset:true}", got, err)
		}
	})

	t.Run("counter", func(t *testing.T) {
		key := prefix + "counter"
		missing := prefix + "counter:missing"
		t.Cleanup(func() { c.Delete(ctx, key); c.Delete(ctx, missing) })

		existed, err := c.SetCounter(ctx, key, 5)
		if err != nil || existed {
			t.Errorf("SetCounter new = %v err=%v, want false", existed, err)
		}
		if v, err := c.Get(ctx, key); err != nil || v != "5" {
			t.Errorf("Get after SetCounter = %q err=%v, want 5", v, err)
		}
		existed, err = c.SetCounter(ctx, key, 7)
		if err != nil || !existed {
			t.Errorf("SetCounter existing = %v err=%v, want true", existed, err)
		}
		if v, err := c.Incr(ctx, key); err != nil || v != 8 {
			t.Errorf("Incr = %d err=%v, want 8", v, err)
		}
		existed, err = c.ResetCounter(ctx, key)
		if err != nil || !existed {
			t.Errorf("ResetCounter existing = %v err=%v, want true", existed, err)
		}
		if v, err := c.Get(ctx, key); err != nil || v != "0" {
			t.Errorf("Get after ResetCounter = %q err=%v, want 0", v, err)
		}
		existed, err = c.ResetCounter(ctx, missing)
		if err != nil || existed {
			t.Errorf("ResetCounter missing = %v err=%v, want false", existed, err)
		}
	})

	t.Run("keys", func(t *testing.T) {
		keys := []string{prefix + "k1", prefix + "k2", prefix + "k3", prefix + "other:x"}
		t.Cleanup(func() {
			for _, k := range keys {
				c.Delete(ctx, k)
			}
		})
		for _, k := range keys {
			if err := c.Set(ctx, k, "1"); err != nil {
				t.Fatalf("Set %s: %v", k, err)
			}
		}

		found, err := c.Keys(ctx, prefix+"k?")
		sort.Strings(found)
		if err != nil || !reflect.DeepEqual(found, []string{prefix + "k1", prefix + "k2", prefix + "k3"}) {
			t.Errorf("Keys = %v err=%v, want k1 k2 k3", found, err)
		}
	})
}
