package redisstore

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/trace-fitness/trace/internal/agents"
	"github.com/trace-fitness/trace/internal/causal"
)

const (
	ttlGraph   = 365 * 24 * time.Hour
	ttlLog     = 90 * 24 * time.Hour
	ttlPlan    = 7 * 24 * time.Hour
	ttlProfile = 365 * 24 * time.Hour
	maxLogs    = 90 // keep last 90 workout logs per user
)

type Store struct {
	rdb *redis.Client
}

func New(addr, password string, db int) (*Store, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis connect: %w", err)
	}
	return &Store{rdb: rdb}, nil
}

// ── key helpers — all prefixed with userID to enforce isolation ──────────────

func keyGraph(userID string) string   { return fmt.Sprintf("trace:user:%s:causal_graph", userID) }
func keyProfile(userID string) string { return fmt.Sprintf("trace:user:%s:profile", userID) }
func keyLogs(userID string) string    { return fmt.Sprintf("trace:user:%s:workout_logs", userID) }
func keyPlan(userID, date string) string {
	return fmt.Sprintf("trace:user:%s:plan:%s", userID, date)
}

// ── Causal Graph ─────────────────────────────────────────────────────────────

func (s *Store) GetGraph(ctx context.Context, userID string) (*causal.CausalGraph, error) {
	raw, err := s.rdb.Get(ctx, keyGraph(userID)).Bytes()
	if err == redis.Nil {
		return causal.NewGraph(userID), nil
	}
	if err != nil {
		return nil, fmt.Errorf("get graph: %w", err)
	}
	var g causal.CausalGraph
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, fmt.Errorf("unmarshal graph: %w", err)
	}
	return &g, nil
}

func (s *Store) SaveGraph(ctx context.Context, g *causal.CausalGraph) error {
	raw, err := json.Marshal(g)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, keyGraph(g.UserID), raw, ttlGraph).Err()
}

// ── User Profile ─────────────────────────────────────────────────────────────

func (s *Store) GetProfile(ctx context.Context, userID string) (*agents.UserProfile, error) {
	raw, err := s.rdb.Get(ctx, keyProfile(userID)).Bytes()
	if err == redis.Nil {
		return &agents.UserProfile{UserID: userID}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get profile: %w", err)
	}
	var p agents.UserProfile
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) SaveProfile(ctx context.Context, p *agents.UserProfile) error {
	p.UpdatedAt = time.Now()
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, keyProfile(p.UserID), raw, ttlProfile).Err()
}

// ── Workout Logs ─────────────────────────────────────────────────────────────

func (s *Store) AppendLog(ctx context.Context, log *agents.WorkoutLog) error {
	raw, err := json.Marshal(log)
	if err != nil {
		return err
	}
	key := keyLogs(log.UserID)
	pipe := s.rdb.TxPipeline()
	pipe.RPush(ctx, key, raw)
	pipe.LTrim(ctx, key, -maxLogs, -1) // keep most recent maxLogs
	pipe.Expire(ctx, key, ttlLog)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *Store) GetRecentLogs(ctx context.Context, userID string, limit int) ([]*agents.WorkoutLog, error) {
	raws, err := s.rdb.LRange(ctx, keyLogs(userID), -int64(limit), -1).Result()
	if err != nil {
		return nil, fmt.Errorf("get logs: %w", err)
	}
	var logs []*agents.WorkoutLog
	for _, r := range raws {
		var l agents.WorkoutLog
		if err := json.Unmarshal([]byte(r), &l); err != nil {
			continue
		}
		logs = append(logs, &l)
	}
	return logs, nil
}

// ── Workout Plans ─────────────────────────────────────────────────────────────

func (s *Store) SavePlan(ctx context.Context, plan *agents.WorkoutPlan) error {
	raw, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, keyPlan(plan.UserID, plan.Date), raw, ttlPlan).Err()
}

func (s *Store) GetPlan(ctx context.Context, userID, date string) (*agents.WorkoutPlan, error) {
	raw, err := s.rdb.Get(ctx, keyPlan(userID, date)).Bytes()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get plan: %w", err)
	}
	var plan agents.WorkoutPlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return nil, err
	}
	return &plan, nil
}
