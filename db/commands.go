package db

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type credentials struct {
	Admin    string `json:"admin"`
	Exchange string `json:"exchange"`
}

type Stand struct {
	ctx      context.Context
	root     string
	runtime  string
	native   bool
	password credentials
	env      []string
}

func New(ctx context.Context, root string, native bool) (*Stand, error) {
	runtime := filepath.Join(root, ".runtime")
	if err := os.MkdirAll(runtime, 0700); err != nil {
		return nil, err
	}
	password, err := loadCredentials(runtime)
	if err != nil {
		return nil, fmt.Errorf("учётные данные стенда: %w", err)
	}
	return &Stand{
		ctx: ctx, root: root, runtime: runtime, native: native, password: password,
		env: append(os.Environ(), "PGPASSWORD="+password.Admin, "FITNESS_ADMIN_PASSWORD="+password.Admin,
			"PGCLIENTENCODING=UTF8", "PGCONNECT_TIMEOUT=5"),
	}, nil
}

func randomHex(size int) (string, error) {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func loadCredentials(runtime string) (credentials, error) {
	path := filepath.Join(runtime, "credentials.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := createCredentials(runtime, path); err != nil {
			return credentials{}, err
		}
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return credentials{}, err
	}
	var result credentials
	if json.Unmarshal(data, &result) != nil || result.Admin == "" || result.Exchange == "" {
		return credentials{}, fmt.Errorf("в %s ожидаются пароли admin и exchange", path)
	}
	return result, nil
}

func createCredentials(runtime, path string) error {
	admin, err := randomHex(24)
	if err != nil {
		return err
	}
	exchange, err := randomHex(24)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(runtime, ".credentials-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(credentials{Admin: admin, Exchange: exchange})
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if err := os.Link(file.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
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
	timeout := 2 * time.Minute
	if name == "docker" && len(args) > 1 && args[1] == "up" {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(l.ctx, timeout)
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

func (l *Stand) compose(args ...string) error {
	output, err := l.run("", "docker", append([]string{"compose"}, args...)...)
	if output != "" {
		fmt.Println(output)
	}
	return err
}

type sqlParams map[string]string

func (l *Stand) psql(n node, database, source string, scalar bool, params sqlParams) (string, error) {
	var command string
	var args []string
	if l.native {
		host, port := l.endpoint(n)
		command = "psql"
		args = []string{"-h", host, "-p", port}
	} else {
		command = "docker"
		args = []string{"compose", "exec", "-T", "-e", "PGPASSWORD", n.name, "psql", "-h", "127.0.0.1"}
	}
	args = append(args, "-X", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", database, "-f", "-")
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
	output, err := l.run(source, command, args...)
	if err != nil {
		return "", fmt.Errorf("%s: %w", n.name, err)
	}
	return output, nil
}

func (l *Stand) execSQL(n node, source string, params sqlParams) error {
	_, err := l.psql(n, "fitness", source, false, params)
	return err
}

func (l *Stand) scalar(n node, source string, params sqlParams) (string, error) {
	return l.psql(n, "fitness", source, true, params)
}

func (l *Stand) sqlFile(n node, name string, params sqlParams) (string, error) {
	source, err := os.ReadFile(filepath.Join(l.root, "db", "sql", name))
	if err != nil {
		return "", err
	}
	output, err := l.psql(n, "fitness", string(source), false, params)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return output, nil
}
