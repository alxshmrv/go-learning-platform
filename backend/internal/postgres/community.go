package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"platform/backend/internal/community"
	"platform/backend/internal/dbsql"
)

type CommunityRepository struct{ pool *pgxpool.Pool }

func NewCommunityRepository(pool *pgxpool.Pool) *CommunityRepository {
	return &CommunityRepository{pool: pool}
}

func (repository *CommunityRepository) ListThreads(ctx context.Context, target community.Target, cursor community.Cursor, limit int) ([]community.Thread, error) {
	rows, err := dbsql.New(repository.pool).ListCommunityThreadRows(ctx, dbsql.ListCommunityThreadRowsParams{
		TargetKind: string(target.Kind), TargetID: target.ID, HasCursor: cursor.Valid,
		CursorCreatedAt: timestamp(cursor), CursorID: cursor.ID, PageLimit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list community threads: %w", err)
	}
	threads := make([]community.Thread, 0)
	rootIndexes := make(map[string]int)
	for _, row := range rows {
		comment, err := communityComment(row.ID, row.TargetKind, row.TargetID, row.ParentCommentID, row.AuthorSub, row.AuthorName, row.Body, row.HiddenAt, row.DeletedAt, row.CreatedAt, row.AuthorRestricted)
		if err != nil {
			return nil, fmt.Errorf("list community threads: %w", err)
		}
		index, exists := rootIndexes[row.RootID]
		if !exists {
			if comment.ParentID != "" {
				return nil, fmt.Errorf("list community threads: reply precedes root")
			}
			rootIndexes[row.RootID] = len(threads)
			threads = append(threads, community.Thread{Root: comment, Replies: make([]community.Comment, 0)})
			continue
		}
		threads[index].Replies = append(threads[index].Replies, comment)
	}
	return threads, nil
}

func (repository *CommunityRepository) Create(ctx context.Context, input community.CreateInput) (community.Comment, error) {
	id, err := communityID()
	if err != nil {
		return community.Comment{}, err
	}
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return community.Comment{}, fmt.Errorf("begin community comment: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)
	restricted, err := queries.LockCommunityMemberState(ctx, input.Subject)
	if err != nil {
		return community.Comment{}, fmt.Errorf("lock community member: %w", err)
	}
	if restricted {
		return community.Comment{}, community.ErrWriteRestricted
	}
	exists, err := queries.CommunityTargetExists(ctx, dbsql.CommunityTargetExistsParams{TargetKind: string(input.Target.Kind), TargetID: input.Target.ID})
	if err != nil {
		return community.Comment{}, fmt.Errorf("validate community target: %w", err)
	}
	if !exists {
		return community.Comment{}, community.ErrNotFound
	}
	if input.ParentID != "" {
		parent, err := queries.GetCommunityReplyRootForUpdate(ctx, input.ParentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return community.Comment{}, community.ErrReplyUnavailable
		}
		if err != nil {
			return community.Comment{}, fmt.Errorf("lock community reply root: %w", err)
		}
		if parent.ParentCommentID.Valid || parent.TargetKind != string(input.Target.Kind) || parent.TargetID != input.Target.ID || parent.HiddenAt.Valid || parent.DeletedAt.Valid {
			return community.Comment{}, community.ErrReplyUnavailable
		}
	}
	if _, err := queries.InsertCommunityComment(ctx, dbsql.InsertCommunityCommentParams{
		ID: id, TargetKind: string(input.Target.Kind), TargetID: input.Target.ID,
		ParentCommentID: nullableText(input.ParentID), AuthorSub: input.Subject,
		Body: pgtype.Text{String: input.Body, Valid: true},
	}); err != nil {
		return community.Comment{}, fmt.Errorf("insert community comment: %w", err)
	}
	row, err := queries.GetCommunityComment(ctx, id)
	if err != nil {
		return community.Comment{}, fmt.Errorf("read community comment: %w", err)
	}
	comment, err := communityComment(row.ID, row.TargetKind, row.TargetID, row.ParentCommentID, row.AuthorSub, row.AuthorName, row.Body, row.HiddenAt, row.DeletedAt, row.CreatedAt, row.AuthorRestricted)
	if err != nil {
		return community.Comment{}, fmt.Errorf("read community comment: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return community.Comment{}, fmt.Errorf("commit community comment: %w", err)
	}
	return comment, nil
}

func (repository *CommunityRepository) DeleteOwned(ctx context.Context, subject, id string) error {
	return repository.delete(ctx, subject, id, true)
}

func (repository *CommunityRepository) DeleteAny(ctx context.Context, adminSub, id string) error {
	return repository.delete(ctx, adminSub, id, false)
}

func (repository *CommunityRepository) delete(ctx context.Context, actorSub, id string, ownerOnly bool) error {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin community delete: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)
	comment, err := queries.GetCommunityCommentForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return community.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock community comment: %w", err)
	}
	if ownerOnly && comment.AuthorSub != actorSub {
		return community.ErrForbidden
	}
	if !comment.DeletedAt.Valid {
		if _, err := queries.SoftDeleteCommunityComment(ctx, dbsql.SoftDeleteCommunityCommentParams{DeletedBySub: nullableText(actorSub), ID: id}); err != nil {
			return fmt.Errorf("delete community comment: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit community delete: %w", err)
	}
	return nil
}

func (repository *CommunityRepository) SetHidden(ctx context.Context, adminSub, id string, hidden bool) error {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin community visibility: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)
	comment, err := queries.GetCommunityCommentForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return community.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock community comment: %w", err)
	}
	if comment.DeletedAt.Valid {
		return community.ErrReplyUnavailable
	}
	if comment.HiddenAt.Valid != hidden {
		if _, err := queries.SetCommunityCommentHidden(ctx, dbsql.SetCommunityCommentHiddenParams{Hidden: hidden, HiddenBySub: nullableText(adminSub), ID: id}); err != nil {
			return fmt.Errorf("set community visibility: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit community visibility: %w", err)
	}
	return nil
}

func (repository *CommunityRepository) ListModeration(ctx context.Context, cursor community.Cursor, limit int) ([]community.Comment, error) {
	rows, err := dbsql.New(repository.pool).ListCommunityModerationRows(ctx, dbsql.ListCommunityModerationRowsParams{
		HasCursor: cursor.Valid, CursorCreatedAt: timestamp(cursor), CursorID: cursor.ID, PageLimit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list community moderation: %w", err)
	}
	comments := make([]community.Comment, len(rows))
	for index, row := range rows {
		comments[index], err = communityComment(row.ID, row.TargetKind, row.TargetID, row.ParentCommentID, row.AuthorSub, row.AuthorName, row.Body, row.HiddenAt, row.DeletedAt, row.CreatedAt, row.AuthorRestricted)
		if err != nil {
			return nil, fmt.Errorf("list community moderation: %w", err)
		}
	}
	return comments, nil
}

func (repository *CommunityRepository) SetRestriction(ctx context.Context, adminSub, userSub string, restricted bool) error {
	_, err := dbsql.New(repository.pool).SetCommunityCommentRestriction(ctx, dbsql.SetCommunityCommentRestrictionParams{
		UserSub: userSub, Restricted: restricted, RestrictedBySub: adminSub,
	})
	if err != nil {
		return fmt.Errorf("set community restriction: %w", err)
	}
	return nil
}

func communityComment(id, kind, targetID string, parent pgtype.Text, authorSub, authorName string, body pgtype.Text, hiddenAt, deletedAt, createdAt pgtype.Timestamptz, restricted bool) (community.Comment, error) {
	if !createdAt.Valid {
		return community.Comment{}, errors.New("invalid persisted community timestamp")
	}
	return community.Comment{
		ID: id, Target: community.Target{Kind: community.TargetKind(kind), ID: targetID}, ParentID: parent.String,
		AuthorSub: authorSub, AuthorName: authorName, Body: body.String, Hidden: hiddenAt.Valid,
		Deleted: deletedAt.Valid, AuthorRestricted: restricted, CreatedAt: createdAt.Time.UTC(),
	}, nil
}

func timestamp(cursor community.Cursor) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: cursor.CreatedAt, Valid: cursor.Valid}
}

func nullableText(value string) pgtype.Text { return pgtype.Text{String: value, Valid: value != ""} }

func communityID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate community comment id: %w", err)
	}
	return "comment-" + hex.EncodeToString(bytes), nil
}
