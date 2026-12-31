package api

import (
	"encoding/json"
	"net/http"
	"strconv"
)

func (s *Server) registerPostgres(mux *http.ServeMux) {
	mux.HandleFunc("POST /users/register", s.handleUsersRegister)
	mux.HandleFunc("POST /users/update_username", s.handleUsersUpdateUsername)
	mux.HandleFunc("POST /users/update_language", s.handleUsersUpdateLanguage)
	mux.HandleFunc("POST /users/update_role_id", s.handleUsersUpdateRoleID)
	mux.HandleFunc("POST /blacklist/register", s.handleBlacklistRegister)
	mux.HandleFunc("POST /blacklist/delete", s.handleBlacklistDelete)
	mux.HandleFunc("POST /blacklist/update_reason", s.handleBlacklistUpdateReason)
	mux.HandleFunc("POST /blacklist/get_users", s.handleBlacklistGetUsers)
	mux.HandleFunc("POST /blacklist/get_users_by_service", s.handleBlacklistGetUsersByService)
	mux.HandleFunc("POST /games/register", s.handleGamesRegister)
	mux.HandleFunc("POST /games/delete", s.handleGamesDelete)
	mux.HandleFunc("POST /games/update_name", s.handleGamesUpdateName)
	mux.HandleFunc("POST /items/register", s.handleItemsRegister)
	mux.HandleFunc("POST /items/simple_register", s.handleItemsSimpleRegister)
	mux.HandleFunc("POST /items/delete", s.handleItemsDelete)
	mux.HandleFunc("POST /items/update_stats", s.handleItemsUpdateStats)
	mux.HandleFunc("POST /items/update_hist_min", s.handleItemsUpdateHistMin)
	mux.HandleFunc("POST /items/update_hist_max", s.handleItemsUpdateHistMax)
	mux.HandleFunc("POST /items/identify_external", s.handleItemsIdentifyExternal)
	mux.HandleFunc("POST /items/get_by_name", s.handleItemsGetByName)
	mux.HandleFunc("POST /languages/register", s.handleLanguagesRegister)
	mux.HandleFunc("POST /languages/simple_register", s.handleLanguagesSimpleRegister)
	mux.HandleFunc("POST /languages/update_translation", s.handleLanguagesUpdateTranslation)
	mux.HandleFunc("POST /languages/delete", s.handleLanguagesDelete)
	mux.HandleFunc("POST /languages/get_available", s.handleLanguagesGetAvailable)
	mux.HandleFunc("POST /notify_subscriptions/register", s.handleNotifySubscriptionsRegister)
	mux.HandleFunc("POST /notify_subscriptions/delete", s.handleNotifySubscriptionsDelete)
	mux.HandleFunc("POST /roles/register", s.handleRolesRegister)
	mux.HandleFunc("POST /roles/delete", s.handleRolesDelete)
	mux.HandleFunc("POST /services/register", s.handleServicesRegister)
	mux.HandleFunc("POST /services/delete", s.handleServicesDelete)
	mux.HandleFunc("POST /system_data/write", s.handleSystemDataWrite)
	mux.HandleFunc("POST /system_data/read", s.handleSystemDataRead)
	mux.HandleFunc("POST /system_data/delete", s.handleSystemDataDelete)
	mux.HandleFunc("POST /tariffs/register", s.handleTariffsRegister)
	mux.HandleFunc("POST /tariffs/get_tracking_items_limit", s.handleTariffsGetTrackingItemsLimit)
	mux.HandleFunc("POST /tariffs/get_whole_info", s.handleTariffsGetWholeInfo)
	mux.HandleFunc("POST /tariffs/update_name", s.handleTariffsUpdateName)
	mux.HandleFunc("POST /tariffs/delete", s.handleTariffsDelete)
	mux.HandleFunc("POST /tracking_targets/register", s.handleTrackingTargetsRegister)
	mux.HandleFunc("POST /tracking_targets/update_name", s.handleTrackingTargetsUpdateName)
	mux.HandleFunc("POST /tracking_targets/delete", s.handleTrackingTargetsDelete)
}

// topicUserRegistration — топик, в который api-gateway кладёт сообщения
// регистрации; их читает консюмер services/user-registration.
const topicUserRegistration = "user-registration"

// userRegistrationMessage — тело сообщения топика user-registration. Формат
// совпадает с registration.Message консюмера services/user-registration.
// language_id в контракт не входит: консюмер передаёт в БД nil, и функция
// users_register подставляет 1 (en).
type userRegistrationMessage struct {
	ServiceID      int32   `json:"service_id"`
	ExternalUserID int64   `json:"external_user_id"`
	Username       *string `json:"username"`
	TruthLanguage  string  `json:"truth_language"`
}

func (s *Server) handleUsersRegister(w http.ResponseWriter, r *http.Request) {
	var req usersRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	// Регистрация асинхронная: эндпоинт кладёт сообщение в Kafka, а пользователя
	// регистрирует консюмер services/user-registration. Ответ 200 означает лишь,
	// что сообщение принято, а не что пользователь уже в БД.
	msg, err := json.Marshal(userRegistrationMessage{
		ServiceID:      req.ServiceID,
		ExternalUserID: req.ExternalUserID,
		Username:       req.Username,
		TruthLanguage:  req.TruthLanguage,
	})
	if err != nil {
		respondError(w, err)
		return
	}
	key := []byte(strconv.FormatInt(req.ExternalUserID, 10))
	call(w, func() (any, error) {
		return nil, s.ks.Send(r.Context(), topicUserRegistration, key, msg)
	})
}

func (s *Server) handleUsersUpdateUsername(w http.ResponseWriter, r *http.Request) {
	var req usersUpdateUsernameRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.UsersUpdateUsername(r.Context(), req.ServiceID, req.ExternalUserID, req.Username)
		return nil, err
	})
}

func (s *Server) handleUsersUpdateLanguage(w http.ResponseWriter, r *http.Request) {
	var req usersUpdateLanguageRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.UsersUpdateLanguage(r.Context(), req.ServiceID, req.ExternalUserID, req.LanguageCode)
		return nil, err
	})
}

func (s *Server) handleUsersUpdateRoleID(w http.ResponseWriter, r *http.Request) {
	var req usersUpdateRoleIDRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.UsersUpdateRoleID(r.Context(), req.UserID, req.RoleID)
		return nil, err
	})
}

func (s *Server) handleBlacklistRegister(w http.ResponseWriter, r *http.Request) {
	var req blacklistRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.BlacklistRegister(r.Context(), req.UserID, req.OperatorUserID, req.BanReason)
		return nil, err
	})
}

func (s *Server) handleBlacklistDelete(w http.ResponseWriter, r *http.Request) {
	var req blacklistDeleteRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.BlacklistDelete(r.Context(), req.UserID, req.OperatorUserID)
		return nil, err
	})
}

func (s *Server) handleBlacklistUpdateReason(w http.ResponseWriter, r *http.Request) {
	var req blacklistUpdateReasonRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.BlacklistUpdateReason(r.Context(), req.UserID, req.OperatorUserID, req.BanReason)
		return nil, err
	})
}

func (s *Server) handleBlacklistGetUsers(w http.ResponseWriter, r *http.Request) {
	var req blacklistGetUsersRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.OperatorUserID <= 0 {
		respondJSON(w, http.StatusBadRequest, envelope{Error: "поле operator_user_id обязательно"})
		return
	}
	call(w, func() (any, error) {
		return s.pg.BlacklistGetUsers(r.Context(), req.OperatorUserID)
	})
}

func (s *Server) handleBlacklistGetUsersByService(w http.ResponseWriter, r *http.Request) {
	var req blacklistGetUsersByServiceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.OperatorUserID <= 0 {
		respondJSON(w, http.StatusBadRequest, envelope{Error: "поле operator_user_id обязательно"})
		return
	}
	if req.ServiceID <= 0 {
		respondJSON(w, http.StatusBadRequest, envelope{Error: "поле service_id обязательно"})
		return
	}
	call(w, func() (any, error) {
		return s.pg.BlacklistGetUsersByService(r.Context(), req.OperatorUserID, req.ServiceID)
	})
}

func (s *Server) handleGamesRegister(w http.ResponseWriter, r *http.Request) {
	var req gamesRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.GamesRegister(r.Context(), req.GameName)
		return nil, err
	})
}

func (s *Server) handleGamesDelete(w http.ResponseWriter, r *http.Request) {
	var req gameIDRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.GamesDelete(r.Context(), req.GameID)
		return nil, err
	})
}

func (s *Server) handleGamesUpdateName(w http.ResponseWriter, r *http.Request) {
	var req gamesUpdateNameRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.GamesUpdateName(r.Context(), req.GameID, req.GameName)
		return nil, err
	})
}

func (s *Server) handleItemsRegister(w http.ResponseWriter, r *http.Request) {
	var req itemsPayloadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.ItemsRegister(r.Context(), req.Items)
		return nil, err
	})
}

func (s *Server) handleItemsSimpleRegister(w http.ResponseWriter, r *http.Request) {
	var req itemsPayloadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.ItemsSimpleRegister(r.Context(), req.Items)
		return nil, err
	})
}

func (s *Server) handleItemsDelete(w http.ResponseWriter, r *http.Request) {
	var req itemsDeleteRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.ItemsDelete(r.Context(), req.ItemIDs)
		return nil, err
	})
}

func (s *Server) handleItemsUpdateStats(w http.ResponseWriter, r *http.Request) {
	var req itemsPayloadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.ItemsUpdateStats(r.Context(), req.Items)
		return nil, err
	})
}

func (s *Server) handleItemsUpdateHistMin(w http.ResponseWriter, r *http.Request) {
	var req itemsPayloadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.ItemsUpdateHistMin(r.Context(), req.Items)
		return nil, err
	})
}

func (s *Server) handleItemsUpdateHistMax(w http.ResponseWriter, r *http.Request) {
	var req itemsPayloadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.ItemsUpdateHistMax(r.Context(), req.Items)
		return nil, err
	})
}

func (s *Server) handleItemsIdentifyExternal(w http.ResponseWriter, r *http.Request) {
	var req itemsPayloadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.pg.ItemsIdentifyExternal(r.Context(), req.Items)
	})
}

func (s *Server) handleItemsGetByName(w http.ResponseWriter, r *http.Request) {
	var req itemsGetByNameRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.pg.ItemsGetByName(r.Context(), req.ItemName)
	})
}

func (s *Server) handleLanguagesRegister(w http.ResponseWriter, r *http.Request) {
	var req languagesRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.LanguagesRegister(r.Context(), req.LanguageCode, req.Translation)
		return nil, err
	})
}

func (s *Server) handleLanguagesSimpleRegister(w http.ResponseWriter, r *http.Request) {
	var req languagesSimpleRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.LanguagesSimpleRegister(r.Context(), req.LanguageCode)
		return nil, err
	})
}

func (s *Server) handleLanguagesUpdateTranslation(w http.ResponseWriter, r *http.Request) {
	var req languagesUpdateTranslationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.LanguagesUpdateTranslation(r.Context(), req.LanguageID, req.Translation)
		return nil, err
	})
}

func (s *Server) handleLanguagesDelete(w http.ResponseWriter, r *http.Request) {
	var req languageIDRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.LanguagesDelete(r.Context(), req.LanguageID)
		return nil, err
	})
}

func (s *Server) handleLanguagesGetAvailable(w http.ResponseWriter, r *http.Request) {
	var req struct{}
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.pg.LanguagesGetAvailable(r.Context())
	})
}

func (s *Server) handleNotifySubscriptionsRegister(w http.ResponseWriter, r *http.Request) {
	var req notifySubscriptionsRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.pg.NotifySubscriptionsRegister(r.Context(), req.ServiceID, req.ExternalUserID,
			req.GameID, req.ExternalItemID, req.TrackingTargetID, req.PreferredPrice)
	})
}

func (s *Server) handleNotifySubscriptionsDelete(w http.ResponseWriter, r *http.Request) {
	var req notifySubscriptionsDeleteRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.NotifySubscriptionsDelete(r.Context(), req.ServiceID, req.ExternalUserID,
			req.GameID, req.ExternalItemID)
		return nil, err
	})
}

func (s *Server) handleRolesRegister(w http.ResponseWriter, r *http.Request) {
	var req rolesRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.RolesRegister(r.Context(), req.RoleName, req.RoleCanManageBans)
		return nil, err
	})
}

func (s *Server) handleRolesDelete(w http.ResponseWriter, r *http.Request) {
	var req roleIDRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.RolesDelete(r.Context(), req.RoleID)
		return nil, err
	})
}

func (s *Server) handleServicesRegister(w http.ResponseWriter, r *http.Request) {
	var req servicesRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.ServicesRegister(r.Context(), req.ServiceName)
		return nil, err
	})
}

func (s *Server) handleServicesDelete(w http.ResponseWriter, r *http.Request) {
	var req serviceIDRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.ServicesDelete(r.Context(), req.ServiceID)
		return nil, err
	})
}

func (s *Server) handleSystemDataWrite(w http.ResponseWriter, r *http.Request) {
	var req systemDataWriteRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.SystemDataWrite(r.Context(), req.SystemDataKey, req.SystemDataValue)
		return nil, err
	})
}

func (s *Server) handleSystemDataRead(w http.ResponseWriter, r *http.Request) {
	var req systemDataKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.pg.SystemDataRead(r.Context(), req.SystemDataKey)
	})
}

func (s *Server) handleSystemDataDelete(w http.ResponseWriter, r *http.Request) {
	var req systemDataKeyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.SystemDataDelete(r.Context(), req.SystemDataKey)
		return nil, err
	})
}

func (s *Server) handleTariffsRegister(w http.ResponseWriter, r *http.Request) {
	var req tariffsRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.TariffsRegister(r.Context(), req.TariffName, req.TariffTrackingItemsLimit,
			req.TariffIncludeUserCaching, req.TariffIncludePriorityNotification)
		return nil, err
	})
}

func (s *Server) handleTariffsGetTrackingItemsLimit(w http.ResponseWriter, r *http.Request) {
	var req tariffIDRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.pg.TariffsGetTrackingItemsLimit(r.Context(), req.TariffID)
	})
}

func (s *Server) handleTariffsGetWholeInfo(w http.ResponseWriter, r *http.Request) {
	var req tariffIDRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		return s.pg.TariffsGetWholeInfo(r.Context(), req.TariffID)
	})
}

func (s *Server) handleTariffsUpdateName(w http.ResponseWriter, r *http.Request) {
	var req tariffsUpdateNameRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.TariffsUpdateName(r.Context(), req.TariffID, req.TariffName)
		return nil, err
	})
}

func (s *Server) handleTariffsDelete(w http.ResponseWriter, r *http.Request) {
	var req tariffIDRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.TariffsDelete(r.Context(), req.TariffID)
		return nil, err
	})
}

func (s *Server) handleTrackingTargetsRegister(w http.ResponseWriter, r *http.Request) {
	var req trackingTargetsRegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.TrackingTargetsRegister(r.Context(), req.TrackingTargetName)
		return nil, err
	})
}

func (s *Server) handleTrackingTargetsUpdateName(w http.ResponseWriter, r *http.Request) {
	var req trackingTargetsUpdateNameRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.TrackingTargetsUpdateName(r.Context(), req.TrackingTargetID, req.TrackingTargetName)
		return nil, err
	})
}

func (s *Server) handleTrackingTargetsDelete(w http.ResponseWriter, r *http.Request) {
	var req trackingTargetIDRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	call(w, func() (any, error) {
		err := s.pg.TrackingTargetsDelete(r.Context(), req.TrackingTargetID)
		return nil, err
	})
}
