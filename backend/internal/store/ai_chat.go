package store

import (
	"context"
	"encoding/json"

	"monticlass/backend/internal/model"
)

func (s *Store) CreateAIConversation(ctx context.Context, userID int64, title string) (int64, error) {
	var id int64
	err := s.PG.QueryRow(ctx, `
	  INSERT INTO ai_conversations (user_id, title) VALUES ($1, $2)
	  RETURNING id`, userID, title).Scan(&id)
	return id, err
}

func (s *Store) ListAIConversations(ctx context.Context, userID int64, limit int) ([]model.AIConversation, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.PG.Query(ctx, `
	  SELECT c.id, c.title, c.created_at, c.updated_at, COUNT(m.id)
	    FROM ai_conversations c
	    LEFT JOIN ai_messages m ON m.conversation_id = c.id
	   WHERE c.user_id = $1
	   GROUP BY c.id
	   ORDER BY c.updated_at DESC
	   LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AIConversation, 0, limit)
	for rows.Next() {
		var c model.AIConversation
		if err := rows.Scan(&c.ID, &c.Title, &c.CreatedAt, &c.UpdatedAt, &c.MessageCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetAIConversation(ctx context.Context, userID, id int64) (*model.AIConversation, error) {
	var c model.AIConversation
	err := s.PG.QueryRow(ctx, `
	  SELECT c.id, c.title, c.created_at, c.updated_at,
	         (SELECT COUNT(*) FROM ai_messages m WHERE m.conversation_id = c.id)
	    FROM ai_conversations c
	   WHERE c.id = $1 AND c.user_id = $2`, id, userID).
		Scan(&c.ID, &c.Title, &c.CreatedAt, &c.UpdatedAt, &c.MessageCount)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) ListAIMessages(ctx context.Context, userID, conversationID int64, limit int) ([]model.AIChatMessage, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.PG.Query(ctx, `
	  SELECT id, conversation_id, role, content, reasoning, proposals, created_at
	    FROM (
	      SELECT m.id, m.conversation_id, m.role, m.content, m.reasoning, m.proposals, m.created_at
	        FROM ai_messages m
	        JOIN ai_conversations c ON c.id = m.conversation_id
	       WHERE m.conversation_id = $1 AND c.user_id = $2
	       ORDER BY m.id DESC
	       LIMIT $3
	    ) latest
	   ORDER BY id ASC`, conversationID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AIChatMessage, 0, limit)
	for rows.Next() {
		var m model.AIChatMessage
		var proposals []byte
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content,
			&m.Reasoning, &proposals, &m.CreatedAt); err != nil {
			return nil, err
		}
		if len(proposals) > 0 {
			m.Proposals = json.RawMessage(proposals)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) AppendAIMessage(ctx context.Context, conversationID int64, role, content, reasoning string, proposals any) error {
	var raw []byte
	if proposals != nil {
		raw, _ = json.Marshal(proposals)
	}
	_, err := s.PG.Exec(ctx, `
	  INSERT INTO ai_messages (conversation_id, role, content, reasoning, proposals)
	  VALUES ($1,$2,$3,$4,$5)`,
		conversationID, role, content, reasoning, raw)
	if err != nil {
		return err
	}
	_, _ = s.PG.Exec(ctx, `UPDATE ai_conversations SET updated_at = now() WHERE id = $1`, conversationID)
	return nil
}

func (s *Store) DeleteAIConversation(ctx context.Context, userID, id int64) error {
	_, err := s.PG.Exec(ctx, `DELETE FROM ai_conversations WHERE id = $1 AND user_id = $2`, id, userID)
	return err
}
