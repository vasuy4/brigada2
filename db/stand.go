package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type node struct {
	name       string
	id         int
	dockerPort int
}

var (
	office = node{name: "office", id: 3, dockerPort: 55432}
	club1  = node{name: "club1", id: 1, dockerPort: 55433}
	club2  = node{name: "club2", id: 2, dockerPort: 55434}
	nodes  = []node{office, club1, club2}
	clubs  = []node{club1, club2}
)

func (l *Stand) endpoint(n node) (host, port string) {
	if l.native {
		return "127.0.0.1", strconv.Itoa(n.dockerPort + 1000)
	}
	return n.name, "5432"
}

func (l *Stand) stage(n node, step, filename string, params sqlParams) error {
	done, err := l.scalar(n, "SELECT 1 FROM lab.seed_step WHERE name = :'step';", sqlParams{"step": step})
	if err != nil || done == "1" {
		return err
	}
	_, err = l.sqlFile(n, filename, params)
	return err
}

func (l *Stand) foreignServers(n node) error {
	remoteA, remoteB := "club1_data", "club2_data"
	sourceA, sourceB := club1, club2
	if n != office {
		remoteA, remoteB = "office_data", "peer_data"
		sourceA = office
		if n == club2 {
			sourceB = club1
		}
	}
	hostA, portA := l.endpoint(sourceA)
	hostB, portB := l.endpoint(sourceB)
	return l.stage(n, "foreign_servers", "foreign_servers.sql", sqlParams{
		"remote_a": remoteA, "host_a": hostA, "port_a": portA,
		"remote_b": remoteB, "host_b": hostB, "port_b": portB,
		"exchange_password": l.password.Exchange,
	})
}

func (l *Stand) subscribe(target, source node, publications []string, daily bool) error {
	name := "sub_" + target.name + "_" + source.name
	if daily {
		name += "_daily"
	}
	exists, err := l.scalar(target, "SELECT 1 FROM pg_subscription WHERE subname = :'name';", sqlParams{"name": name})
	if err != nil || exists == "1" {
		return err
	}
	host, port := l.endpoint(source)
	password := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(l.password.Exchange)
	conninfo := fmt.Sprintf("host=%s port=%s dbname=fitness user=fitness_exchange password='%s' connect_timeout=5", host, port, password)
	publicationList := strings.Join(publications, ", ")
	statement := fmt.Sprintf("CREATE SUBSCRIPTION %s CONNECTION :'conninfo' PUBLICATION %s "+
		"WITH (copy_data = false, origin = none, enabled = %t);", name, publicationList, !daily)
	return l.execSQL(target, statement, sqlParams{"conninfo": conninfo})
}

func (l *Stand) wait(targets []node, statement, label string, params sqlParams) error {
	ctx, cancel := context.WithTimeout(l.ctx, 40*time.Second)
	defer cancel()
	stand := *l
	stand.ctx = ctx
	pending := append([]node(nil), targets...)
	for len(pending) > 0 {
		remaining := pending[:0]
		for _, n := range pending {
			ready, err := stand.scalar(n, statement, params)
			if err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
			if ready != "t" {
				remaining = append(remaining, n)
			}
		}
		pending = remaining
		if len(pending) == 0 {
			return nil
		}
		if err := sleep(ctx, 350*time.Millisecond); err != nil {
			names := make([]string, 0, len(pending))
			for _, n := range pending {
				names = append(names, n.name)
			}
			return fmt.Errorf("%s (%s): %w", label, strings.Join(names, ", "), err)
		}
	}
	return nil
}

func sleep(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (l *Stand) Sync() error {
	for _, club := range clubs {
		if _, err := l.sqlFile(club, "sync_reference.sql", nil); err != nil {
			return err
		}
	}
	_, err := l.sqlFile(office, "sync_daily.sql", nil)
	if err != nil {
		return err
	}
	fmt.Println("Справочники, посещения и оборудование синхронизированы.")
	return nil
}

func (l *Stand) Up() error {
	fmt.Println("Запуск PostgreSQL на трёх узлах…")
	if l.native {
		if err := l.startNative(); err != nil {
			return err
		}
	} else if err := l.compose("up", "-d", "--wait", office.name, club1.name, club2.name); err != nil {
		return err
	}
	fmt.Println("Проверка схемы и настройка репликации…")
	if err := l.prepareNodes(); err != nil {
		return err
	}
	fmt.Println("Подготовка данных…")
	if err := l.seed(); err != nil {
		return err
	}
	if err := l.Sync(); err != nil {
		return err
	}
	if !l.native {
		return l.compose("up", "-d", "daily-sync")
	}
	return nil
}

func (l *Stand) prepareNodes() error {
	for _, n := range nodes {
		exists, err := l.scalar(n, "SELECT to_regclass('lab.seed_step');", nil)
		if err != nil {
			return err
		}
		if exists == "" {
			if _, err := l.sqlFile(n, "schema.sql", nil); err != nil {
				return err
			}
		}
		if err := l.stage(n, "node", "node.sql", sqlParams{
			"node_id": strconv.Itoa(n.id), "exchange_password": l.password.Exchange,
		}); err != nil {
			return err
		}
	}
	for _, n := range nodes {
		if err := l.foreignServers(n); err != nil {
			return err
		}
	}
	for _, target := range nodes {
		for _, source := range nodes {
			if target == source {
				continue
			}
			publications := []string{"client_versions"}
			if source != office {
				publications = append(publications, "memberships")
				if target == office {
					publications = append(publications, "training_rollup")
				}
			}
			if err := l.subscribe(target, source, publications, false); err != nil {
				return err
			}
		}
	}
	for _, club := range clubs {
		if err := l.subscribe(office, club, []string{"daily_rollup"}, true); err != nil {
			return err
		}
	}
	return nil
}

func (l *Stand) seed() error {
	if err := l.stage(office, "reference", "seed_reference.sql", nil); err != nil {
		return err
	}
	for _, club := range clubs {
		if _, err := l.sqlFile(club, "sync_reference.sql", nil); err != nil {
			return err
		}
		if err := l.stage(club, "clients", "seed_clients.sql", nil); err != nil {
			return err
		}
	}
	if err := l.wait(nodes, "SELECT count(*) >= 90 FROM client;", "Доставка клиентов", nil); err != nil {
		return err
	}
	for _, club := range clubs {
		if err := l.stage(club, "memberships", "seed_memberships.sql", nil); err != nil {
			return err
		}
	}
	if err := l.wait(nodes, "SELECT count(*) >= 111 FROM membership;", "Доставка абонементов", nil); err != nil {
		return err
	}
	for _, club := range clubs {
		if err := l.stage(club, "operations", "seed_operations.sql", nil); err != nil {
			return err
		}
	}
	return l.wait([]node{office}, "SELECT count(*) >= 130 FROM training_booking;", "Доставка тренировок и записей", nil)
}

func (l *Stand) Queries() error {
	reports := []struct {
		node node
		file string
	}{
		{club1, "queries_client.sql"},
		{club1, "queries_club.sql"},
		{office, "queries_office.sql"},
	}
	for _, report := range reports {
		output, err := l.sqlFile(report.node, report.file, nil)
		if err != nil {
			return err
		}
		fmt.Println(output)
	}
	return nil
}

func (l *Stand) CheckData() error {
	for _, n := range nodes {
		fmt.Printf("\n=== %s ===\n", n.name)
		output, err := l.sqlFile(n, "verify.sql", nil)
		if err != nil {
			return err
		}
		fmt.Println(output)
	}
	return nil
}

func (l *Stand) Schedule() error {
	pidFile := filepath.Join(l.pgData(office), "postmaster.pid")
	var officeStart string
	if l.native {
		var err error
		officeStart, err = postmasterIdentity(pidFile)
		if err != nil {
			return err
		}
	}
	const interval = 24 * time.Hour
	nextSync := time.Now().Add(interval)
	fmt.Println("Суточный обмен запланирован, первый запуск через 24 часа")
	for {
		if err := sleep(l.ctx, min(time.Minute, time.Until(nextSync))); err != nil {
			return nil
		}
		if l.native {
			current, err := postmasterIdentity(pidFile)
			if errors.Is(err, os.ErrNotExist) || (err == nil && current != officeStart) {
				return nil
			}
			if err != nil {
				return err
			}
		}
		if time.Now().Before(nextSync) {
			continue
		}
		if err := l.Sync(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		nextSync = nextSync.Add(interval)
	}
}

func postmasterIdentity(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	lines := strings.SplitN(string(data), "\n", 4)
	return strings.Join(lines[:min(3, len(lines))], "\n"), nil
}

func (l *Stand) Stop() error {
	if !l.native {
		return l.compose("stop")
	}
	var stopErr error
	for _, n := range nodes {
		data := l.pgData(n)
		if _, err := os.Stat(filepath.Join(data, "PG_VERSION")); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			stopErr = errors.Join(stopErr, err)
			continue
		}
		running, err := l.nativeRunning(data)
		if err == nil && running {
			_, err = l.run("", "pg_ctl", "-D", data, "-m", "fast", "-w", "stop")
		}
		if err != nil {
			stopErr = errors.Join(stopErr, fmt.Errorf("%s: %w", n.name, err))
		}
	}
	return stopErr
}

func (l *Stand) pgData(n node) string {
	return filepath.Join(l.runtime, "native", n.name)
}

func (l *Stand) nativeRunning(data string) (bool, error) {
	_, err := l.run("", "pg_ctl", "-D", data, "status")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 3 {
		return false, nil
	}
	return err == nil, err
}

func (l *Stand) startNative() error {
	for _, n := range nodes {
		if err := l.startNativeNode(n); err != nil {
			return fmt.Errorf("%s: %w", n.name, err)
		}
	}
	return nil
}

func (l *Stand) startNativeNode(n node) error {
	data := l.pgData(n)
	_, port := l.endpoint(n)
	if _, err := os.Stat(filepath.Join(data, "PG_VERSION")); errors.Is(err, os.ErrNotExist) {
		if err := l.initNative(data, port); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	running, err := l.nativeRunning(data)
	if err != nil {
		return err
	}
	if !running {
		if err := l.launchPostgres(n, data); err != nil {
			return err
		}
	}
	exists, err := l.psql(n, "postgres", "SELECT 1 FROM pg_database WHERE datname = 'fitness';", true, nil)
	if err != nil {
		return err
	}
	if exists == "" {
		if _, err := l.psql(n, "postgres", "CREATE DATABASE fitness;", false, nil); err != nil {
			return err
		}
	}
	fmt.Printf("%s: PostgreSQL готов на порту %s\n", n.name, port)
	return nil
}

func (l *Stand) initNative(data, port string) error {
	parent := filepath.Dir(data)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	password, err := os.CreateTemp(parent, ".initdb-password-*")
	if err != nil {
		return err
	}
	defer os.Remove(password.Name())
	_, writeErr := password.WriteString(l.password.Admin + "\n")
	if err := errors.Join(writeErr, password.Close()); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".initdb-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if _, err := l.run("", "initdb", "-D", tmp, "--username=postgres", "--auth=scram-sha-256",
		"--encoding=UTF8", "--locale=C", "--pwfile="+password.Name()); err != nil {
		return err
	}
	config, err := os.OpenFile(filepath.Join(tmp, "postgresql.conf"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_, writeErr = fmt.Fprintf(config, `
port = %s
listen_addresses = '127.0.0.1'
unix_socket_directories = ''
wal_level = logical
max_replication_slots = 16
max_wal_senders = 16
max_logical_replication_workers = 12
max_worker_processes = 20
`, port)
	if err := errors.Join(writeErr, config.Close()); err != nil {
		return err
	}
	return os.Rename(tmp, data)
}

func (l *Stand) launchPostgres(n node, data string) error {
	base := filepath.Join(filepath.Dir(data), n.name)
	controlLog := base + ".ctl.log"
	log, err := os.Create(controlLog)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(l.ctx, 75*time.Second)
	defer cancel()
	cmd := l.command(ctx, "pg_ctl", "-D", data, "-l", base+".log", "-w", "start")
	cmd.Stdout, cmd.Stderr = log, log
	err = errors.Join(cmd.Run(), log.Close())
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		diagnostics, readErr := os.ReadFile(controlLog)
		return l.commandError("pg_ctl", errors.Join(err, readErr), string(diagnostics)+"\nЖурнал PostgreSQL: "+base+".log")
	}
	return nil
}
