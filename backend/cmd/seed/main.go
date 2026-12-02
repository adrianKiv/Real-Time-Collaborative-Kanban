// Command seed fills a development database with a demo board that is ready to
// be shown during a thesis defence: 3 users, one board, 3 columns and 12 tasks.
// It is idempotent — running it twice does not create duplicates.
package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"kanban/internal/config"
	"kanban/internal/migrations"
	"kanban/internal/models"
)

const (
	demoPassword = "password123"
	boardTitle   = "Demo Kanban"
)

type demoUser struct {
	name  string
	email string
	role  string
}

var demoUsers = []demoUser{
	{"Alice Demo", "alice@demo.test", models.RoleAdmin},
	{"Bob Demo", "bob@demo.test", models.RoleMember},
	{"Carol Demo", "carol@demo.test", models.RoleMember},
}

type demoTask struct {
	column   string
	title    string
	desc     string
	priority string
	assignee string // email, "" = unassigned
	dueIn    int    // days from today, 0 = no due date
}

var demoTasks = []demoTask{
	{"To Do", "Kumpulkan referensi realtime", "Paper CRDT, WebSocket, dan optimistik UI", models.PriorityHigh, "alice@demo.test", 5},
	{"To Do", "Rancang skema pengujian", "Tabel skenario uji + angka target", models.PriorityMedium, "bob@demo.test", 9},
	{"To Do", "Siapkan dataset demo", "3 board, 12 task, 3 user", models.PriorityLow, "", 0},
	{"To Do", "Tulis bab 3", "Metodologi + arsitektur", models.PriorityHigh, "alice@demo.test", 12},
	{"In Progress", "Implementasi presence", "Broadcast daftar user online", models.PriorityMedium, "bob@demo.test", 3},
	{"In Progress", "Uji latensi broadcast", "50 klien, catat p50/p95", models.PriorityHigh, "alice@demo.test", 4},
	{"In Progress", "Rapikan aksesibilitas", "Focus trap, role dialog, label tombol", models.PriorityLow, "carol@demo.test", 0},
	{"In Progress", "Dokumentasi API", "OpenAPI + Swagger UI", models.PriorityMedium, "carol@demo.test", 7},
	{"Done", "Setup CI", "gofmt, vet, build, test, npm build", models.PriorityMedium, "alice@demo.test", 0},
	{"Done", "Hardening server", "Timeout, graceful shutdown, rate limit", models.PriorityHigh, "alice@demo.test", 0},
	{"Done", "Kelola member", "Ubah role, keluarkan, keluar board", models.PriorityMedium, "bob@demo.test", 0},
	{"Done", "Cari & filter task", "Judul, deskripsi, prioritas, assignee", models.PriorityLow, "carol@demo.test", 0},
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	db, err := config.Connect(cfg.Database, true) // quiet SQL logs: this is a data script
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("database pool: %v", err)
	}
	if err := migrations.Run(sqlDB); err != nil {
		log.Fatalf("migrations: %v", err)
	}

	users, err := ensureUsers(db)
	if err != nil {
		log.Fatalf("users: %v", err)
	}

	board, err := ensureBoard(db, users["alice@demo.test"].ID)
	if err != nil {
		log.Fatalf("board: %v", err)
	}

	if err := ensureMembers(db, board.ID, users); err != nil {
		log.Fatalf("members: %v", err)
	}

	columns, err := ensureColumns(db, board.ID)
	if err != nil {
		log.Fatalf("columns: %v", err)
	}

	created, err := ensureTasks(db, columns, users)
	if err != nil {
		log.Fatalf("tasks: %v", err)
	}

	fmt.Printf("board  : #%d %q\n", board.ID, board.Title)
	fmt.Printf("users  : %d (password: %s)\n", len(users), demoPassword)
	for _, u := range demoUsers {
		fmt.Printf("         %-16s %s\n", u.email, u.role)
	}
	fmt.Printf("tasks  : %d baru, %d total di board\n", created, countTasks(db, columns))
	fmt.Println("login  : alice@demo.test /", demoPassword)
	os.Exit(0)
}

func ensureUsers(db *gorm.DB) (map[string]models.User, error) {
	users := make(map[string]models.User, len(demoUsers))

	hash, err := bcrypt.GenerateFromPassword([]byte(demoPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	for _, du := range demoUsers {
		var user models.User
		err := db.First(&user, "LOWER(email) = ?", du.email).Error
		if err == nil {
			users[du.email] = user
			continue
		}
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}

		user = models.User{Name: du.name, Email: du.email, PasswordHash: string(hash)}
		if err := db.Create(&user).Error; err != nil {
			return nil, err
		}
		users[du.email] = user
	}

	return users, nil
}

func ensureBoard(db *gorm.DB, ownerID uint) (*models.Board, error) {
	var board models.Board
	err := db.First(&board, "title = ? AND owner_id = ?", boardTitle, ownerID).Error
	if err == nil {
		return &board, nil
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}

	board = models.Board{
		Title:       boardTitle,
		Description: "Board demo untuk sidang: kolaborasi real-time, presence, dan kelola member.",
		OwnerID:     ownerID,
	}
	if err := db.Create(&board).Error; err != nil {
		return nil, err
	}
	return &board, nil
}

func ensureMembers(db *gorm.DB, boardID uint, users map[string]models.User) error {
	for _, du := range demoUsers {
		user := users[du.email]
		var member models.BoardMember
		err := db.First(&member, "board_id = ? AND user_id = ?", boardID, user.ID).Error
		if err == nil {
			continue
		}
		if err != gorm.ErrRecordNotFound {
			return err
		}
		member = models.BoardMember{BoardID: boardID, UserID: user.ID, Role: du.role}
		if err := db.Create(&member).Error; err != nil {
			return err
		}
	}
	return nil
}

func ensureColumns(db *gorm.DB, boardID uint) (map[string]models.Column, error) {
	defaults := []struct {
		title    string
		position float64
	}{
		{"To Do", 1000},
		{"In Progress", 2000},
		{"Done", 3000},
	}

	columns := make(map[string]models.Column, len(defaults))
	for _, d := range defaults {
		var column models.Column
		err := db.First(&column, "board_id = ? AND title = ?", boardID, d.title).Error
		if err == nil {
			columns[d.title] = column
			continue
		}
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}

		column = models.Column{BoardID: boardID, Title: d.title, Position: d.position}
		if err := db.Create(&column).Error; err != nil {
			return nil, err
		}
		columns[d.title] = column
	}
	return columns, nil
}

func ensureTasks(db *gorm.DB, columns map[string]models.Column, users map[string]models.User) (int, error) {
	// Positions are assigned per column in steps of 1000, continuing after the
	// tasks that already exist so a re-run never reorders the board.
	nextPosition := make(map[uint]float64, len(columns))
	for _, column := range columns {
		var max float64
		db.Model(&models.Task{}).Where("column_id = ?", column.ID).
			Select("COALESCE(MAX(position), 0)").Scan(&max)
		nextPosition[column.ID] = max
	}

	created := 0
	for _, dt := range demoTasks {
		column := columns[dt.column]

		var existing models.Task
		err := db.First(&existing, "column_id = ? AND title = ?", column.ID, dt.title).Error
		if err == nil {
			continue
		}
		if err != gorm.ErrRecordNotFound {
			return created, err
		}

		nextPosition[column.ID] += 1000
		task := models.Task{
			ColumnID:    column.ID,
			Title:       dt.title,
			Description: dt.desc,
			Priority:    dt.priority,
			Position:    nextPosition[column.ID],
		}
		if dt.assignee != "" {
			if user, ok := users[dt.assignee]; ok {
				id := user.ID
				task.AssigneeID = &id
			}
		}
		if dt.dueIn > 0 {
			due := time.Now().AddDate(0, 0, dt.dueIn).Truncate(time.Hour)
			task.DueDate = &due
		}
		if err := db.Create(&task).Error; err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

func countTasks(db *gorm.DB, columns map[string]models.Column) int64 {
	ids := make([]uint, 0, len(columns))
	for _, column := range columns {
		ids = append(ids, column.ID)
	}
	var total int64
	db.Model(&models.Task{}).Where("column_id IN ?", ids).Count(&total)
	return total
}
