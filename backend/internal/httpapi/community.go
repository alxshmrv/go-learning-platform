package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"platform/backend/internal/community"
)

type createCommentRequest struct {
	TargetType      community.TargetKind `json:"targetType"`
	TargetID        string               `json:"targetId"`
	ParentCommentID string               `json:"parentCommentId,omitempty"`
	Body            string               `json:"body"`
}

type visibilityRequest struct {
	Hidden *bool `json:"hidden"`
}

type restrictionRequest struct {
	UserSub    string `json:"userSub"`
	Restricted *bool  `json:"restricted"`
}

type commentDTO struct {
	ID         string               `json:"id"`
	TargetType community.TargetKind `json:"targetType"`
	TargetID   string               `json:"targetId"`
	ParentID   string               `json:"parentCommentId,omitempty"`
	AuthorName string               `json:"authorName"`
	Body       *string              `json:"body"`
	State      string               `json:"state"`
	Own        bool                 `json:"own"`
	CreatedAt  time.Time            `json:"createdAt"`
	Replies    []commentDTO         `json:"replies,omitempty"`
}

type commentsPageDTO struct {
	Comments   []commentDTO `json:"comments"`
	NextCursor string       `json:"nextCursor,omitempty"`
}

type moderationCommentDTO struct {
	ID               string               `json:"id"`
	TargetType       community.TargetKind `json:"targetType"`
	TargetID         string               `json:"targetId"`
	ParentID         string               `json:"parentCommentId,omitempty"`
	AuthorSub        string               `json:"authorSub"`
	AuthorName       string               `json:"authorName"`
	Body             *string              `json:"body"`
	State            string               `json:"state"`
	AuthorRestricted bool                 `json:"authorRestricted"`
	CreatedAt        time.Time            `json:"createdAt"`
}

type moderationPageDTO struct {
	Comments   []moderationCommentDTO `json:"comments"`
	NextCursor string                 `json:"nextCursor,omitempty"`
}

func listComments(service CommunityService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if !queryKeysAllowed(request, "targetType", "targetId", "cursor", "limit") {
			mapError(w, request, community.ErrInvalid)
			return
		}
		targetType, ok := singleQueryValue(request, "targetType", true)
		if !ok {
			mapError(w, request, community.ErrInvalid)
			return
		}
		targetID, ok := singleQueryValue(request, "targetId", true)
		if !ok {
			mapError(w, request, community.ErrInvalid)
			return
		}
		cursor, ok := singleQueryValue(request, "cursor", false)
		if !ok {
			mapError(w, request, community.ErrInvalid)
			return
		}
		limit, ok := pageLimit(request)
		if !ok {
			mapError(w, request, community.ErrInvalid)
			return
		}
		page, err := service.List(request.Context(), community.Target{Kind: community.TargetKind(targetType), ID: targetID}, cursor, limit)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, commentsPageResponse(page, identityFrom(request.Context()).Subject))
	}
}

func createComment(service CommunityService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input createCommentRequest
		if !decodeCommand(w, request, &input, 16<<10) {
			return
		}
		comment, err := service.Create(request.Context(), community.CreateInput{
			Subject:  identityFrom(request.Context()).Subject,
			Target:   community.Target{Kind: input.TargetType, ID: input.TargetID},
			ParentID: input.ParentCommentID, Body: input.Body,
		})
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusCreated, commentResponse(comment, comment.AuthorSub))
	}
}

func deleteComment(service CommunityService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if err := service.Delete(request.Context(), identityFrom(request.Context()).Subject, request.PathValue("commentId")); err != nil {
			mapError(w, request, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func listModerationComments(service CommunityService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if !queryKeysAllowed(request, "cursor", "limit") {
			mapError(w, request, community.ErrInvalid)
			return
		}
		cursor, ok := singleQueryValue(request, "cursor", false)
		if !ok {
			mapError(w, request, community.ErrInvalid)
			return
		}
		limit, ok := pageLimit(request)
		if !ok {
			mapError(w, request, community.ErrInvalid)
			return
		}
		page, err := service.ListModeration(request.Context(), cursor, limit)
		if err != nil {
			mapError(w, request, err)
			return
		}
		response := moderationPageDTO{Comments: make([]moderationCommentDTO, len(page.Comments)), NextCursor: page.NextCursor}
		for index, comment := range page.Comments {
			response.Comments[index] = moderationCommentResponse(comment)
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func setCommentVisibility(service CommunityService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input visibilityRequest
		if !decodeCommand(w, request, &input, 8<<10) {
			return
		}
		if input.Hidden == nil {
			mapError(w, request, community.ErrInvalid)
			return
		}
		if err := service.SetHidden(request.Context(), identityFrom(request.Context()).Subject, request.PathValue("commentId"), *input.Hidden); err != nil {
			mapError(w, request, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func deleteAnyComment(service CommunityService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if err := service.DeleteAny(request.Context(), identityFrom(request.Context()).Subject, request.PathValue("commentId")); err != nil {
			mapError(w, request, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func setCommentRestriction(service CommunityService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input restrictionRequest
		if !decodeCommand(w, request, &input, 8<<10) {
			return
		}
		if input.Restricted == nil {
			mapError(w, request, community.ErrInvalid)
			return
		}
		if err := service.SetRestriction(request.Context(), identityFrom(request.Context()).Subject, input.UserSub, *input.Restricted); err != nil {
			mapError(w, request, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func commentsPageResponse(page community.Page, subject string) commentsPageDTO {
	response := commentsPageDTO{Comments: make([]commentDTO, len(page.Threads)), NextCursor: page.NextCursor}
	for index, thread := range page.Threads {
		root := commentResponse(thread.Root, subject)
		root.Replies = make([]commentDTO, len(thread.Replies))
		for replyIndex, reply := range thread.Replies {
			root.Replies[replyIndex] = commentResponse(reply, subject)
		}
		response.Comments[index] = root
	}
	return response
}

func commentResponse(comment community.Comment, subject string) commentDTO {
	body, state := visibleBody(comment, false)
	return commentDTO{
		ID: comment.ID, TargetType: comment.Target.Kind, TargetID: comment.Target.ID, ParentID: comment.ParentID,
		AuthorName: comment.AuthorName, Body: body, State: state, Own: comment.AuthorSub == subject,
		CreatedAt: comment.CreatedAt,
	}
}

func moderationCommentResponse(comment community.Comment) moderationCommentDTO {
	body, state := visibleBody(comment, true)
	return moderationCommentDTO{
		ID: comment.ID, TargetType: comment.Target.Kind, TargetID: comment.Target.ID, ParentID: comment.ParentID,
		AuthorSub: comment.AuthorSub, AuthorName: comment.AuthorName, Body: body, State: state,
		AuthorRestricted: comment.AuthorRestricted, CreatedAt: comment.CreatedAt,
	}
}

func visibleBody(comment community.Comment, admin bool) (*string, string) {
	if comment.Deleted {
		return nil, "deleted"
	}
	if comment.Hidden && !admin {
		return nil, "hidden"
	}
	body := comment.Body
	if comment.Hidden {
		return &body, "hidden"
	}
	return &body, "visible"
}

func queryKeysAllowed(request *http.Request, allowed ...string) bool {
	set := make(map[string]struct{}, len(allowed))
	for _, key := range allowed {
		set[key] = struct{}{}
	}
	for key := range request.URL.Query() {
		if _, ok := set[key]; !ok {
			return false
		}
	}
	return true
}

func singleQueryValue(request *http.Request, key string, required bool) (string, bool) {
	values, exists := request.URL.Query()[key]
	if !exists {
		return "", !required
	}
	if len(values) != 1 {
		return "", false
	}
	return values[0], !required || values[0] != ""
}

func pageLimit(request *http.Request) (int, bool) {
	value, ok := singleQueryValue(request, "limit", false)
	if !ok || value == "" {
		return 0, ok
	}
	limit, err := strconv.Atoi(value)
	return limit, err == nil
}
