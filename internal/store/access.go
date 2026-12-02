package store

import (
	"errors"
	"github.com/aenix-io/aeman/pkg/gitstore"
	"github.com/aenix-io/aemarket/internal/access"
	"github.com/go-git/go-git/v5/plumbing/object"
	"gopkg.in/yaml.v3"
)

// Policy returns the policy at the current data repository commit.
func (s *Store) Policy() (access.Policy, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	var p access.Policy
	commit, err := s.repo.CommitObject(s.repo.Head())
	if err != nil {
		return p, errors.New("cannot read access policy")
	}
	file, err := commit.File("access/policy.yaml")
	if errors.Is(err, object.ErrFileNotFound) {
		return p, nil
	}
	if err != nil {
		return p, errors.New("cannot read access policy")
	}
	raw, err := file.Contents()
	if err != nil {
		return p, errors.New("cannot read access policy")
	}
	if err = yaml.Unmarshal([]byte(raw), &p); err != nil {
		return p, errors.New("invalid stored access policy")
	}
	return p, nil
}

// SetPolicy commits a policy under the acting user's stable id.
func (s *Store) SetPolicy(actor string, p access.Policy) error {
	raw, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err = s.repo.Commit(gitstore.Action{Name: "access-policy", Actor: actor, Summary: "access: update policy"}, []gitstore.FileWrite{{Path: "access/policy.yaml", Data: raw}})
	if err != nil {
		return errors.New("could not commit access policy")
	}
	select {
	case s.kick <- struct{}{}:
	default:
	}
	return nil
}
