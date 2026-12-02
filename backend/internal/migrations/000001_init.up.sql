-- Initial schema: users, boards, membership, columns, tasks.
-- Every statement is IF NOT EXISTS so a database previously created by
-- AutoMigrate can adopt versioned migrations without a manual baseline.

CREATE TABLE IF NOT EXISTS users (
    id            bigserial PRIMARY KEY,
    name          varchar(120) NOT NULL,
    email         varchar(190) NOT NULL,
    password_hash varchar(255) NOT NULL,
    avatar_url    varchar(500),
    created_at    timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON users (email);

CREATE TABLE IF NOT EXISTS boards (
    id          bigserial PRIMARY KEY,
    title       varchar(160) NOT NULL,
    description text,
    owner_id    bigint NOT NULL,
    created_at  timestamptz,
    CONSTRAINT fk_boards_owner FOREIGN KEY (owner_id)
        REFERENCES users (id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_boards_owner_id ON boards (owner_id);

CREATE TABLE IF NOT EXISTS board_members (
    board_id bigint NOT NULL,
    user_id  bigint NOT NULL,
    role     varchar(20) NOT NULL DEFAULT 'member',
    PRIMARY KEY (board_id, user_id),
    CONSTRAINT fk_board_members_board FOREIGN KEY (board_id)
        REFERENCES boards (id) ON UPDATE CASCADE ON DELETE CASCADE,
    CONSTRAINT fk_board_members_user FOREIGN KEY (user_id)
        REFERENCES users (id) ON UPDATE CASCADE ON DELETE CASCADE,
    CONSTRAINT chk_board_member_role CHECK (role IN ('admin', 'member'))
);

CREATE TABLE IF NOT EXISTS columns (
    id       bigserial PRIMARY KEY,
    board_id bigint NOT NULL,
    title    varchar(160) NOT NULL,
    position double precision NOT NULL DEFAULT 1000,
    CONSTRAINT fk_columns_board FOREIGN KEY (board_id)
        REFERENCES boards (id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_columns_board_id ON columns (board_id);

CREATE TABLE IF NOT EXISTS tasks (
    id          bigserial PRIMARY KEY,
    column_id   bigint NOT NULL,
    title       varchar(200) NOT NULL,
    description text,
    priority    varchar(10) NOT NULL DEFAULT 'medium',
    position    double precision NOT NULL DEFAULT 1000,
    assignee_id bigint,
    due_date    timestamptz,
    created_at  timestamptz,
    CONSTRAINT fk_columns_tasks FOREIGN KEY (column_id)
        REFERENCES columns (id) ON UPDATE CASCADE ON DELETE CASCADE,
    CONSTRAINT fk_tasks_assignee FOREIGN KEY (assignee_id)
        REFERENCES users (id) ON UPDATE CASCADE ON DELETE SET NULL,
    CONSTRAINT chk_task_priority CHECK (priority IN ('low', 'medium', 'high'))
);
CREATE INDEX IF NOT EXISTS idx_tasks_column_id ON tasks (column_id);
CREATE INDEX IF NOT EXISTS idx_tasks_assignee_id ON tasks (assignee_id);
