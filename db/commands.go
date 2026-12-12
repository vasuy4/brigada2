package db

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type credentials struct {
	Admin    string
	Exchange string
}

type Stand struct {
	ctx      context.Context
	root     string
	password credentials
	env      []string
}

func New(ctx context.Context, root string) (*Stand, error) {
	admin, err := readPassword("/run/fitness/admin")
	if err != nil {
		return nil, err
	}
	exchange, err := readPassword("/run/fitness/exchange")
	if err != nil {
		return nil, err
	}
	return &Stand{
		ctx: ctx, root: root, password: credentials{Admin: admin, Exchange: exchange},
		env: append(os.Environ(), "PGPASSWORD="+admin, "PGCLIENTENCODING=UTF8", "PGCONNECT_TIMEOUT=5"),
	}, nil
}

func readPassword(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("учётные данные стенда: %w", err)
	}
	password := strings.TrimSpace(string(data))
	if password == "" {
		return "", fmt.Errorf("пустой файл учётных данных %s", path)
	}
	return password, nil
}

func randomHex(size int) (string, error) {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (l *Stand) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = l.root
	cmd.Env = l.env
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

func (l *Stand) commandError(name string, err error, diagnostics string) error {
	diagnostics = strings.NewReplacer(l.password.Admin, "[скрыто]", l.password.Exchange, "[скрыто]").
		Replace(strings.TrimSpace(diagnostics))
	if diagnostics == "" {
		return fmt.Errorf("%s: %w", name, err)
	}
	return fmt.Errorf("%s: %w\n%s", name, err, diagnostics)
}

func (l *Stand) run(source, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(l.ctx, 2*time.Minute)
	defer cancel()
	cmd := l.command(ctx, name, args...)
	cmd.Stdin = strings.NewReader(source)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		diagnostics := stderr.String()
		if strings.TrimSpace(diagnostics) == "" {
			diagnostics = string(stdout)
		}
		return "", l.commandError(name, err, diagnostics)
	}
	return strings.TrimSpace(string(stdout)), nil
}

type sqlParams map[string]string

func (l *Stand) psql(n node, source string, scalar bool, params sqlParams) (string, error) {
	args := []string{"-h", n.name, "-p", postgresPort, "-X", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "fitness", "-f", "-"}
	if scalar {
		args = append(args, "-qAt")
	}
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		args = append(args, "-v", key+"="+params[key])
	}
	output, err := l.run(source, "psql", args...)
	if err != nil {
		return "", fmt.Errorf("%s: %w", n.name, err)
	}
	return output, nil
}

func (l *Stand) execSQL(n node, source string, params sqlParams) error {
	_, err := l.psql(n, source, false, params)
	return err
}

func (l *Stand) scalar(n node, source string, params sqlParams) (string, error) {
	return l.psql(n, source, true, params)
}

func (l *Stand) sqlFile(n node, name string, params sqlParams) (string, error) {
	source, err := os.ReadFile(filepath.Join(l.root, "db", "sql", name))
	if err != nil {
		return "", err
	}
	output, err := l.psql(n, string(source), false, params)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return output, nil
}
