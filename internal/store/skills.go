package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

const skillColumns = `id, workspace_id, name, description, version, source, source_url, tags_json, enabled, checksum, body,
	created_at_ms, updated_at_ms`

// UpsertSkill creates or updates a workspace skill by name.
func (s *Store) UpsertSkill(ctx context.Context, skill *domain.Skill) error {
	return upsertSkill(ctx, s.db, skill)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// InstallSkill creates a skill, or replaces the one of its name along with
// the files it brought. It returns the skill as stored.
func (s *Store) InstallSkill(ctx context.Context, skill *domain.Skill) (*domain.Skill, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := upsertSkill(ctx, tx, skill); err != nil {
		return nil, fmt.Errorf("install skill: %w", err)
	}
	var id string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM skills WHERE workspace_id = ? AND name = ?`, skill.WorkspaceID, skill.Name).Scan(&id); err != nil {
		return nil, fmt.Errorf("install skill: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM skill_files WHERE skill_id = ?`, id); err != nil {
		return nil, fmt.Errorf("replace skill files: %w", err)
	}
	for _, f := range skill.Files {
		if _, err := tx.ExecContext(ctx, `INSERT INTO skill_files (skill_id, path, executable, size, checksum, content) VALUES (?,?,?,?,?,?)`,
			id, f.Path, boolInt(f.Executable), f.Size, f.Checksum, base64.StdEncoding.EncodeToString(f.Content)); err != nil {
			return nil, fmt.Errorf("save skill file %s: %w", f.Path, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetSkill(ctx, id)
}

// SkillFiles returns a skill's files with their content.
func (s *Store) SkillFiles(ctx context.Context, skillID string) ([]domain.SkillFile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path, executable, size, checksum, content FROM skill_files WHERE skill_id = ? ORDER BY path`, skillID)
	if err != nil {
		return nil, fmt.Errorf("read skill files: %w", err)
	}
	defer rows.Close()
	out := []domain.SkillFile{}
	for rows.Next() {
		var f domain.SkillFile
		var executable int
		var content string
		if err := rows.Scan(&f.Path, &executable, &f.Size, &f.Checksum, &content); err != nil {
			return nil, fmt.Errorf("read skill files: %w", err)
		}
		if f.Content, err = base64.StdEncoding.DecodeString(content); err != nil {
			return nil, fmt.Errorf("read skill file %s: %w", f.Path, err)
		}
		f.Executable = executable != 0
		out = append(out, f)
	}
	return out, rows.Err()
}

// listSkillFiles names the files of a workspace's skills, by skill.
func (s *Store) listSkillFiles(ctx context.Context, workspaceID string) (map[string][]domain.SkillFile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT f.skill_id, f.path, f.executable, f.size, f.checksum FROM skill_files f
		JOIN skills k ON k.id = f.skill_id WHERE k.workspace_id = ? ORDER BY f.path`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list skill files: %w", err)
	}
	defer rows.Close()
	out := map[string][]domain.SkillFile{}
	for rows.Next() {
		var id string
		var f domain.SkillFile
		var executable int
		if err := rows.Scan(&id, &f.Path, &executable, &f.Size, &f.Checksum); err != nil {
			return nil, fmt.Errorf("list skill files: %w", err)
		}
		f.Executable = executable != 0
		out[id] = append(out[id], f)
	}
	return out, rows.Err()
}

func upsertSkill(ctx context.Context, db execer, skill *domain.Skill) error {
	now := time.Now().UTC()
	if skill.CreatedAt.IsZero() {
		skill.CreatedAt = now
	}
	skill.UpdatedAt = now
	if skill.Source == "" {
		skill.Source = "manual"
	}
	tags, err := json.Marshal(skill.Tags)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO skills
		(id, workspace_id, name, description, version, source, source_url, tags_json, enabled, checksum, body, created_at_ms, updated_at_ms)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(workspace_id, name) DO UPDATE SET
			description = excluded.description, version = excluded.version, source = excluded.source,
			source_url = excluded.source_url, tags_json = excluded.tags_json, enabled = excluded.enabled,
			checksum = excluded.checksum, body = excluded.body, updated_at_ms = excluded.updated_at_ms`,
		skill.ID, skill.WorkspaceID, skill.Name, skill.Description, skill.Version, skill.Source, skill.SourceURL,
		string(tags), boolInt(skill.Enabled), skill.Checksum, skill.Body, ms(skill.CreatedAt), ms(skill.UpdatedAt))
	return err
}

// ListSkills returns workspace skills ordered by name.
func (s *Store) ListSkills(ctx context.Context, workspaceID string) ([]*domain.Skill, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+skillColumns+` FROM skills WHERE workspace_id = ? ORDER BY name`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Skill
	for rows.Next() {
		sk, err := scanSkill(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sk)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The store may have one connection, which open rows hold.
	_ = rows.Close()
	files, err := s.listSkillFiles(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	for _, sk := range out {
		sk.Files = files[sk.ID]
	}
	return out, nil
}

// GetSkill returns one skill by id or nil.
func (s *Store) GetSkill(ctx context.Context, id string) (*domain.Skill, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+skillColumns+` FROM skills WHERE id = ?`, id)
	return scanSkill(row)
}

// GetSkillByName returns a workspace skill by name or nil.
func (s *Store) GetSkillByName(ctx context.Context, workspaceID, name string) (*domain.Skill, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+skillColumns+` FROM skills WHERE workspace_id = ? AND name = ?`, workspaceID, name)
	return scanSkill(row)
}

// SetSkillEnabled toggles whether a skill is injected into prompts.
func (s *Store) SetSkillEnabled(ctx context.Context, id string, enabled bool) (*domain.Skill, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE skills SET enabled = ?, updated_at_ms = ? WHERE id = ?`, boolInt(enabled), ms(time.Now()), id); err != nil {
		return nil, err
	}
	return s.GetSkill(ctx, id)
}

// DeleteSkill removes a skill and reports whether a row was deleted.
func (s *Store) DeleteSkill(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM skills WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM skill_files WHERE skill_id = ?`, id); err != nil {
		return false, fmt.Errorf("delete skill files: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func scanSkill(sc interface{ Scan(...any) error }) (*domain.Skill, error) {
	var (
		sk               domain.Skill
		tags             string
		enabled          int
		created, updated int64
	)
	err := sc.Scan(&sk.ID, &sk.WorkspaceID, &sk.Name, &sk.Description, &sk.Version, &sk.Source, &sk.SourceURL,
		&tags, &enabled, &sk.Checksum, &sk.Body, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(tags), &sk.Tags)
	sk.Enabled = enabled != 0
	sk.CreatedAt = fromMS(created)
	sk.UpdatedAt = fromMS(updated)
	return &sk, nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// ListSkillSources returns the repositories the skill market lists, as they
// were added.
func (s *Store) ListSkillSources(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT repo FROM skill_sources ORDER BY created_at_ms, repo`)
	if err != nil {
		return nil, fmt.Errorf("list skill sources: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var repo string
		if err := rows.Scan(&repo); err != nil {
			return nil, fmt.Errorf("list skill sources: %w", err)
		}
		out = append(out, repo)
	}
	return out, rows.Err()
}

// AddSkillSource adds a repository to the skill market.
func (s *Store) AddSkillSource(ctx context.Context, repo string) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO skill_sources (repo, created_at_ms) VALUES (?,?) ON CONFLICT DO NOTHING`,
		repo, ms(time.Now())); err != nil {
		return fmt.Errorf("add skill source: %w", err)
	}
	return nil
}

// RemoveSkillSource takes a repository out of the skill market. Skills
// installed from it stay.
func (s *Store) RemoveSkillSource(ctx context.Context, repo string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM skill_sources WHERE repo = ?`, repo); err != nil {
		return fmt.Errorf("remove skill source: %w", err)
	}
	return nil
}
