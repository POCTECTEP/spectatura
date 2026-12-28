package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// CreateSet создаёт множество из списка значений; пустой список — no-op.
func (c *Client) CreateSet(ctx context.Context, key string, values []string) error {
	if len(values) == 0 {
		return nil
	}
	return c.RDB.SAdd(ctx, key, values).Err()
}

// GetSet возвращает все элементы множества; порядок элементов не гарантируется.
func (c *Client) GetSet(ctx context.Context, key string) ([]string, error) {
	return c.RDB.SMembers(ctx, key).Result()
}

// ResetSet перезаписывает множество: удаляет ключ и создаёт новый из values.
func (c *Client) ResetSet(ctx context.Context, key string, values []string) error {
	if err := c.RDB.Del(ctx, key).Err(); err != nil {
		return err
	}
	if len(values) == 0 {
		return nil
	}
	return c.RDB.SAdd(ctx, key, values).Err()
}

// AddToSet добавляет элементы в множество; пустой список — no-op.
func (c *Client) AddToSet(ctx context.Context, key string, values ...string) error {
	if len(values) == 0 {
		return nil
	}
	return c.RDB.SAdd(ctx, key, values).Err()
}

// RemoveFromSet удаляет элементы из множества; пустой список — no-op.
func (c *Client) RemoveFromSet(ctx context.Context, key string, values ...string) error {
	if len(values) == 0 {
		return nil
	}
	return c.RDB.SRem(ctx, key, values).Err()
}

// IsInSet проверяет, состоит ли элемент в множестве.
func (c *Client) IsInSet(ctx context.Context, key, member string) (bool, error) {
	return c.RDB.SIsMember(ctx, key, member).Result()
}

// CountSet возвращает количество элементов множества.
func (c *Client) CountSet(ctx context.Context, key string) (int64, error) {
	return c.RDB.SCard(ctx, key).Result()
}

// CreateDict создаёт хэш из карты полей; пустая карта — no-op.
func (c *Client) CreateDict(ctx context.Context, key string, fields map[string]string) error {
	if len(fields) == 0 {
		return nil
	}
	return c.RDB.HSet(ctx, key, fields).Err()
}

// GetDict возвращает весь хэш; для отсутствующего ключа — пустая карта.
func (c *Client) GetDict(ctx context.Context, key string) (map[string]string, error) {
	return c.RDB.HGetAll(ctx, key).Result()
}

// ResetDict перезаписывает хэш: удаляет ключ и создаёт новый из fields.
func (c *Client) ResetDict(ctx context.Context, key string, fields map[string]string) error {
	if err := c.RDB.Del(ctx, key).Err(); err != nil {
		return err
	}
	if len(fields) == 0 {
		return nil
	}
	return c.RDB.HSet(ctx, key, fields).Err()
}

// GetDictField возвращает одно поле хэша; пустая строка, если поля нет.
func (c *Client) GetDictField(ctx context.Context, key, field string) (string, error) {
	res, err := c.RDB.HGet(ctx, key, field).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return res, err
}

// SetDictField устанавливает одно поле хэша.
func (c *Client) SetDictField(ctx context.Context, key, field, value string) error {
	return c.RDB.HSet(ctx, key, field, value).Err()
}

// DeleteDictField удаляет одно поле из хэша.
func (c *Client) DeleteDictField(ctx context.Context, key, field string) error {
	return c.RDB.HDel(ctx, key, field).Err()
}

// CountDict возвращает количество полей в хэше.
func (c *Client) CountDict(ctx context.Context, key string) (int64, error) {
	return c.RDB.HLen(ctx, key).Result()
}

// Set устанавливает строковое значение.
func (c *Client) Set(ctx context.Context, key, value string) error {
	return c.RDB.Set(ctx, key, value, 0).Err()
}

// Get возвращает строковое значение; пустая строка, если ключа нет.
func (c *Client) Get(ctx context.Context, key string) (string, error) {
	res, err := c.RDB.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return res, err
}

// Delete удаляет ключ.
func (c *Client) Delete(ctx context.Context, key string) error {
	return c.RDB.Del(ctx, key).Err()
}

// Exists проверяет существование ключа.
func (c *Client) Exists(ctx context.Context, key string) (bool, error) {
	n, err := c.RDB.Exists(ctx, key).Result()
	return n > 0, err
}

// Expire устанавливает время жизни ключа; false — ключ не найден.
func (c *Client) Expire(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	return c.RDB.Expire(ctx, key, ttl).Result()
}

// SetJSON сохраняет произвольный объект как JSON; ttl ≤ 0 — без срока жизни.
func (c *Client) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	serialized, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("redis: сериализовать JSON для ключа %q: %w", key, err)
	}
	if ttl > 0 {
		return c.RDB.SetEx(ctx, key, serialized, ttl).Err()
	}
	return c.RDB.Set(ctx, key, serialized, 0).Err()
}

// GetJSON возвращает значение по ключу, распакованное из JSON; nil, если ключа нет.
// Если по ключу лежал не JSON, возвращается исходная строка.
func (c *Client) GetJSON(ctx context.Context, key string) (any, error) {
	data, err := c.RDB.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var obj any
	if err := json.Unmarshal(data, &obj); err != nil {
		return string(data), nil
	}
	return obj, nil
}

// ResetJSON перезаписывает JSON-данные: удаляет ключ и пишет новые.
func (c *Client) ResetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	if err := c.RDB.Del(ctx, key).Err(); err != nil {
		return err
	}
	return c.SetJSON(ctx, key, value, ttl)
}

// GetJSONField возвращает одно поле JSON-объекта; nil — поля нет или значение
// по ключу не является объектом.
func (c *Client) GetJSONField(ctx context.Context, key, field string) (any, error) {
	obj, err := c.GetJSON(ctx, key)
	if err != nil {
		return nil, err
	}
	dict, ok := obj.(map[string]any)
	if !ok {
		return nil, nil
	}
	return dict[field], nil
}

// UpdateJSONField обновляет поле JSON-объекта, поддерживая вложенные поля через
// точечную нотацию ('settings.theme'); false — ключ отсутствует или его значение
// не является объектом. Остаток срока жизни ключа сохраняется.
func (c *Client) UpdateJSONField(ctx context.Context, key, field string, value any) (bool, error) {
	obj, err := c.GetJSON(ctx, key)
	if err != nil {
		return false, err
	}
	dict, ok := obj.(map[string]any)
	if !ok {
		return false, nil
	}

	ttl, err := c.RDB.TTL(ctx, key).Result()
	if err != nil {
		return false, err
	}

	path := strings.Split(field, ".")
	target := dict
	for _, part := range path[:len(path)-1] {
		next, ok := target[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			target[part] = next
		}
		target = next
	}
	target[path[len(path)-1]] = value

	if err := c.SetJSON(ctx, key, dict, ttl); err != nil {
		return false, err
	}
	return true, nil
}

// Invalidate удаляет ключ (семантический алиас Delete).
func (c *Client) Invalidate(ctx context.Context, key string) error {
	return c.Delete(ctx, key)
}

// SetCounter устанавливает счётчик; возвращает, существовал ли ключ до записи.
func (c *Client) SetCounter(ctx context.Context, key string, value int64) (bool, error) {
	existed, err := c.Exists(ctx, key)
	if err != nil {
		return false, err
	}
	if err := c.Set(ctx, key, strconv.FormatInt(value, 10)); err != nil {
		return false, err
	}
	return existed, nil
}

// Incr увеличивает счётчик на 1; при отсутствии ключа создаёт его со значением 1
// и возвращает новое значение.
func (c *Client) Incr(ctx context.Context, key string) (int64, error) {
	return c.RDB.Incr(ctx, key).Result()
}

// ResetCounter обнуляет счётчик; возвращает, существовал ли ключ.
func (c *Client) ResetCounter(ctx context.Context, key string) (bool, error) {
	existed, err := c.Exists(ctx, key)
	if err != nil {
		return false, err
	}
	if !existed {
		return false, nil
	}
	return true, c.Set(ctx, key, "0")
}

// Keys возвращает все ключи по шаблону. Опасно для продакшена: KEYS блокирует
// сервер на большой базе — использовать только на малых базах или для отладки.
func (c *Client) Keys(ctx context.Context, pattern string) ([]string, error) {
	return c.RDB.Keys(ctx, pattern).Result()
}

// FlushAll полностью очищает базу (FLUSHALL); опасная операция.
func (c *Client) FlushAll(ctx context.Context) error {
	return c.RDB.FlushAll(ctx).Err()
}
