package db

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const postgresPort = "5432"

type node struct {
	name string
	id   int
}

var (
	office = node{name: "office", id: 3}
	club1  = node{name: "club1", id: 1}
	club2  = node{name: "club2", id: 2}
	nodes  = []node{office, club1, club2}
	clubs  = []node{club1, club2}
)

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
	return l.stage(n, "foreign_servers", "foreign_servers.sql", sqlParams{
		"remote_a": remoteA, "host_a": sourceA.name, "port_a": postgresPort,
		"remote_b": remoteB, "host_b": sourceB.name, "port_b": postgresPort,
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
	password := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(l.password.Exchange)
	conninfo := fmt.Sprintf("host=%s port=%s dbname=fitness user=fitness_exchange password='%s' connect_timeout=5", source.name, postgresPort, password)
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

func (l *Stand) Initialize() error {
	fmt.Println("Проверка схемы и настройка репликации…")
	if err := l.prepareNodes(); err != nil {
		return err
	}
	fmt.Println("Подготовка данных…")
	if err := l.seed(); err != nil {
		return err
	}
	return l.Sync()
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

func (l *Stand) Schedule() {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-ticker.C:
			if err := l.Sync(); err != nil && l.ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}
	}
}
