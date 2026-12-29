package api

import (
	"net/http"
	"time"

	kafkago "github.com/segmentio/kafka-go"
)

func (s *Server) registerKafka(mux *http.ServeMux) {
	mux.HandleFunc("POST /kafka/send", s.handleKafkaSend)
	mux.HandleFunc("POST /kafka/get_unread", s.handleKafkaGetUnread)
	mux.HandleFunc("POST /kafka/get_unread/no-mark", s.handleKafkaGetUnreadNoMark)
}

func (s *Server) handleKafkaSend(w http.ResponseWriter, r *http.Request) {
	var req kafkaSendRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Topic == "" {
		respondJSON(w, http.StatusBadRequest, envelope{Error: "поле topic обязательно"})
		return
	}
	call(w, func() (any, error) {
		return nil, s.ks.Send(r.Context(), req.Topic, nil, []byte(req.Message))
	})
}

func (s *Server) handleKafkaGetUnread(w http.ResponseWriter, r *http.Request) {
	var req kafkaGetUnreadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Topic == "" {
		respondJSON(w, http.StatusBadRequest, envelope{Error: "поле topic обязательно"})
		return
	}
	if req.Group == "" {
		respondJSON(w, http.StatusBadRequest, envelope{Error: "поле group обязательно"})
		return
	}
	call(w, func() (any, error) {
		msgs, err := s.ks.ReadAll(r.Context(), req.Topic, req.Group)
		if err != nil {
			return nil, err
		}
		return kafkaMessagesResponse(msgs), nil
	})
}

func (s *Server) handleKafkaGetUnreadNoMark(w http.ResponseWriter, r *http.Request) {
	var req kafkaGetUnreadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Topic == "" {
		respondJSON(w, http.StatusBadRequest, envelope{Error: "поле topic обязательно"})
		return
	}
	if req.Group == "" {
		respondJSON(w, http.StatusBadRequest, envelope{Error: "поле group обязательно"})
		return
	}
	call(w, func() (any, error) {
		msgs, err := s.ks.ReadUnreadWithoutMark(r.Context(), req.Topic, req.Group)
		if err != nil {
			return nil, err
		}
		return kafkaMessagesResponse(msgs), nil
	})
}

type kafkaMessageResponse struct {
	Partition int       `json:"partition"`
	Offset    int64     `json:"offset"`
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	Timestamp time.Time `json:"timestamp"`
}

func kafkaMessagesResponse(msgs []kafkago.Message) []kafkaMessageResponse {
	out := make([]kafkaMessageResponse, 0, len(msgs))
	for _, msg := range msgs {
		out = append(out, kafkaMessageResponse{
			Partition: msg.Partition,
			Offset:    msg.Offset,
			Key:       string(msg.Key),
			Value:     string(msg.Value),
			Timestamp: msg.Time,
		})
	}
	return out
}
