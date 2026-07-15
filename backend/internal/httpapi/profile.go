package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"platform/backend/internal/profile"
)

const maxProfileBodyBytes = 8 << 10

type profileResponse struct {
	Subject          string `json:"subject"`
	DisplayName      string `json:"displayName"`
	AutoExpandCSharp bool   `json:"autoExpandCSharp"`
	HasAvatar        bool   `json:"hasAvatar"`
	AvatarURL        string `json:"avatarUrl,omitempty"`
}

type updateProfileRequest struct {
	DisplayName      string `json:"displayName"`
	AutoExpandCSharp bool   `json:"autoExpandCSharp"`
}

func getProfile(service ProfileService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		value, err := service.Get(request.Context(), identityFrom(request.Context()))
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, profileDTO(value))
	}
}

func updateProfile(service ProfileService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		request.Body = http.MaxBytesReader(w, request.Body, maxProfileBodyBytes)
		decoder := json.NewDecoder(request.Body)
		decoder.DisallowUnknownFields()
		var input updateProfileRequest
		if err := decoder.Decode(&input); err != nil {
			writeProblem(w, http.StatusBadRequest, "Invalid Request", "Expected a valid profile document.")
			return
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			writeProblem(w, http.StatusBadRequest, "Invalid Request", "Expected one JSON document.")
			return
		}

		value, err := service.Update(request.Context(), identityFrom(request.Context()), input.DisplayName, input.AutoExpandCSharp)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, profileDTO(value))
	}
}

func putAvatar(service ProfileService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		request.Body = http.MaxBytesReader(w, request.Body, profile.MaxAvatarBytes)
		data, err := io.ReadAll(request.Body)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeProblem(w, http.StatusRequestEntityTooLarge, "Content Too Large", profile.ErrInvalidAvatar.Error())
				return
			}
			writeProblem(w, http.StatusBadRequest, "Invalid Request", profile.ErrInvalidAvatar.Error())
			return
		}
		declaredType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || declaredType != http.DetectContentType(data) {
			writeProblem(w, http.StatusBadRequest, "Invalid Request", profile.ErrInvalidAvatar.Error())
			return
		}

		value, err := service.PutAvatar(request.Context(), identityFrom(request.Context()), declaredType, data)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, profileDTO(value))
	}
}

func getAvatar(service ProfileService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		body, contentType, err := service.OpenAvatar(request.Context(), identityFrom(request.Context()))
		if err != nil {
			mapError(w, request, err)
			return
		}
		defer body.Close()

		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = io.Copy(w, body)
	}
}

func deleteAvatar(service ProfileService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		value, err := service.DeleteAvatar(request.Context(), identityFrom(request.Context()))
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, profileDTO(value))
	}
}

func profileDTO(value profile.Profile) profileResponse {
	response := profileResponse{
		Subject:          value.Subject,
		DisplayName:      value.DisplayName,
		AutoExpandCSharp: value.AutoExpandCSharp,
		HasAvatar:        value.AvatarObjectKey != "",
	}
	if response.HasAvatar {
		response.AvatarURL = "/api/v1/profile/avatar"
	}
	return response
}

type adminSessionResponse struct {
	Subject string   `json:"subject"`
	Roles   []string `json:"roles"`
}

func adminSession(w http.ResponseWriter, request *http.Request) {
	identity := identityFrom(request.Context())
	writeJSON(w, http.StatusOK, adminSessionResponse{Subject: identity.Subject, Roles: identity.Roles})
}
