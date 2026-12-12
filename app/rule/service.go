package rule

import (
	"context"
	"time"
)

// Engine runs rules. Both calls return once the change is saved.
type Engine interface {
	Add(ctx context.Context, r *Rule) error
	Remove(ctx context.Context, user, id string) error
}

// Service creates, lists and deletes rules.
type Service struct {
	rules   *Repository
	engine  Engine
	created func(*Rule)
	now     func() time.Time
}

// NewService makes the service. created is told about every new rule once it is saved.
func NewService(rules *Repository, engine Engine, created func(*Rule)) *Service {
	return &Service{rules: rules, engine: engine, created: created, now: time.Now}
}

// Create checks a rule and starts it.
func (s *Service) Create(ctx context.Context, user string, body []byte) (*Rule, error) {
	r, err := New(user, body, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.engine.Add(ctx, r); err != nil {
		return nil, err
	}
	s.created(r)
	return r, nil
}

// List returns a user's rules, oldest first.
func (s *Service) List(user string) ([]*Rule, error) { return s.rules.ByUser(user) }

// Delete stops a rule and deletes it. The alerts it has given stay.
func (s *Service) Delete(ctx context.Context, user, id string) error {
	return s.engine.Remove(ctx, user, id)
}
