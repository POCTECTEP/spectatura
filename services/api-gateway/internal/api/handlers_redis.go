package api

import (
	"net/http"
	"time"
)

func (s *Server) registerRedis(mux *http.ServeMux) {
	mux.HandleFunc("POST /redis/create_set", s.handleRedisCreateSet)
	mux.HandleFunc("POST /redis/get_set", s.handleRedisGetSet)
	mux.HandleFunc("POST /redis/reset_set", s.handleRedisResetSet)
	mux.HandleFunc("POST /redis/add_to_set", s.handleRedisAddToSet)
	mux.HandleFunc("POST /redis/remove_from_set", s.handleRedisRemoveFromSet)
	mux.HandleFunc("POST /redis/is_in_set", s.handleRedisIsInSet)
	mux.HandleFunc("POST /redis/count_set", s.handleRedisCountSet)
	mux.HandleFunc("POST /redis/create_dict", s.handleRedisCreateDict)
	mux.HandleFunc("POST /redis/get_dict", s.handleRedisGetDict)
	mux.HandleFunc("POST /redis/reset_dict", s.handleRedisResetDict)
	mux.HandleFunc("POST /redis/get_dict_field", s.handleRedisGetDictField)
	mux.HandleFunc("POST /redis/set_dict_field", s.handleRedisSetDictField)
	mux.HandleFunc("POST /redis/delete_dict_field", s.handleRedisDeleteDictField)
	mux.HandleFunc("POST /redis/count_dict", s.handleRedisCountDict)
	mux.HandleFunc("POST /redis/set", s.handleRedisSet)
	mux.HandleFunc("POST /redis/get", s.handleRedisGet)
	mux.HandleFunc("POST /redis/delete", s.handleRedisDelete)
	mux.HandleFunc("POST /redis/exists", s.handleRedisExists)
	mux.HandleFunc("POST /redis/expire", s.handleRedisExpire)
	mux.HandleFunc("POST /redis/set_json", s.handleRedisSetJSON)
	mux.HandleFunc("POST /redis/get_json", s.handleRedisGetJSON)
	mux.HandleFunc("POST /redis/reset_json", s.handleRedisResetJSON)
	mux.HandleFunc("POST /redis/get_json_field", s.handleRedisGetJSONField)
	mux.HandleFunc("POST /redis/update_json_field", s.handleRedisUpdateJSONField)
	mux.HandleFunc("POST /redis/invalidate", s.handleRedisInvalidate)
	mux.HandleFunc("POST /redis/set_counter", s.handleRedisSetCounter)
	mux.HandleFunc("POST /redis/incr", s.handleRedisIncr)
	mux.HandleFunc("POST /redis/reset_counter", s.handleRedisResetCounter)
	mux.HandleFunc("POST /redis/keys", s.handleRedisKeys)
	mux.HandleFunc("POST /redis/flush_all", s.handleRedisFlushAll)
}

func (s *Server) handleRedisCreateSet(w http.ResponseWriter, r *http.Request) {
	var req redisValuesRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.CreateSet(r.Context(), req.Key, req.Values)
		return nil, err
	})
}

func (s *Server) handleRedisGetSet(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.GetSet(r.Context(), req.Key)
	})
}

func (s *Server) handleRedisResetSet(w http.ResponseWriter, r *http.Request) {
	var req redisValuesRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.ResetSet(r.Context(), req.Key, req.Values)
		return nil, err
	})
}

func (s *Server) handleRedisAddToSet(w http.ResponseWriter, r *http.Request) {
	var req redisValuesRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.AddToSet(r.Context(), req.Key, req.Values...)
		return nil, err
	})
}

func (s *Server) handleRedisRemoveFromSet(w http.ResponseWriter, r *http.Request) {
	var req redisValuesRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.RemoveFromSet(r.Context(), req.Key, req.Values...)
		return nil, err
	})
}

func (s *Server) handleRedisIsInSet(w http.ResponseWriter, r *http.Request) {
	var req redisMemberRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.IsInSet(r.Context(), req.Key, req.Member)
	})
}

func (s *Server) handleRedisCountSet(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.CountSet(r.Context(), req.Key)
	})
}

func (s *Server) handleRedisCreateDict(w http.ResponseWriter, r *http.Request) {
	var req redisDictRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.CreateDict(r.Context(), req.Key, req.Fields)
		return nil, err
	})
}

func (s *Server) handleRedisGetDict(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.GetDict(r.Context(), req.Key)
	})
}

func (s *Server) handleRedisResetDict(w http.ResponseWriter, r *http.Request) {
	var req redisDictRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.ResetDict(r.Context(), req.Key, req.Fields)
		return nil, err
	})
}

func (s *Server) handleRedisGetDictField(w http.ResponseWriter, r *http.Request) {
	var req redisFieldRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.GetDictField(r.Context(), req.Key, req.Field)
	})
}

func (s *Server) handleRedisSetDictField(w http.ResponseWriter, r *http.Request) {
	var req redisDictFieldSetRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.SetDictField(r.Context(), req.Key, req.Field, req.Value)
		return nil, err
	})
}

func (s *Server) handleRedisDeleteDictField(w http.ResponseWriter, r *http.Request) {
	var req redisFieldRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.DeleteDictField(r.Context(), req.Key, req.Field)
		return nil, err
	})
}

func (s *Server) handleRedisCountDict(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.CountDict(r.Context(), req.Key)
	})
}

func (s *Server) handleRedisSet(w http.ResponseWriter, r *http.Request) {
	var req redisStringValueRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.Set(r.Context(), req.Key, req.Value)
		return nil, err
	})
}

func (s *Server) handleRedisGet(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.Get(r.Context(), req.Key)
	})
}

func (s *Server) handleRedisDelete(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.Delete(r.Context(), req.Key)
		return nil, err
	})
}

func (s *Server) handleRedisExists(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.Exists(r.Context(), req.Key)
	})
}

func (s *Server) handleRedisExpire(w http.ResponseWriter, r *http.Request) {
	var req redisExpireRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.Expire(r.Context(), req.Key, time.Duration(req.TTLSeconds)*time.Second)
	})
}

func (s *Server) handleRedisSetJSON(w http.ResponseWriter, r *http.Request) {
	var req redisJSONRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.SetJSON(r.Context(), req.Key, req.Value, time.Duration(req.TTLSeconds)*time.Second)
		return nil, err
	})
}

func (s *Server) handleRedisGetJSON(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.GetJSON(r.Context(), req.Key)
	})
}

func (s *Server) handleRedisResetJSON(w http.ResponseWriter, r *http.Request) {
	var req redisJSONRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.ResetJSON(r.Context(), req.Key, req.Value, time.Duration(req.TTLSeconds)*time.Second)
		return nil, err
	})
}

func (s *Server) handleRedisGetJSONField(w http.ResponseWriter, r *http.Request) {
	var req redisFieldRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.GetJSONField(r.Context(), req.Key, req.Field)
	})
}

func (s *Server) handleRedisUpdateJSONField(w http.ResponseWriter, r *http.Request) {
	var req redisJSONFieldRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.UpdateJSONField(r.Context(), req.Key, req.Field, req.Value)
	})
}

func (s *Server) handleRedisInvalidate(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.Invalidate(r.Context(), req.Key)
		return nil, err
	})
}

func (s *Server) handleRedisSetCounter(w http.ResponseWriter, r *http.Request) {
	var req redisCounterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.SetCounter(r.Context(), req.Key, req.Value)
	})
}

func (s *Server) handleRedisIncr(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.Incr(r.Context(), req.Key)
	})
}

func (s *Server) handleRedisResetCounter(w http.ResponseWriter, r *http.Request) {
	var req redisKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.ResetCounter(r.Context(), req.Key)
	})
}

func (s *Server) handleRedisKeys(w http.ResponseWriter, r *http.Request) {
	var req redisKeysRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.rds.Keys(r.Context(), req.Pattern)
	})
}

func (s *Server) handleRedisFlushAll(w http.ResponseWriter, r *http.Request) {
	var req struct{}
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.rds.FlushAll(r.Context())
		return nil, err
	})
}
