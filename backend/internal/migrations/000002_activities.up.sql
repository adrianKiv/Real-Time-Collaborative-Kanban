-- Board audit trail: who changed what, when. Feeds the evaluation chapter.
CREATE TABLE IF NOT EXISTS activities (
    id          bigserial PRIMARY KEY,
    board_id    bigint NOT NULL,
    actor_id    bigint NOT NULL,
    action      varchar(40) NOT NULL,
    entity_type varchar(20) NOT NULL,
    entity_id   bigint NOT NULL,
    summary     varchar(200),
    created_at  timestamptz,
    CONSTRAINT fk_activities_board FOREIGN KEY (board_id)
        REFERENCES boards (id) ON UPDATE CASCADE ON DELETE CASCADE,
    CONSTRAINT fk_activities_actor FOREIGN KEY (actor_id)
        REFERENCES users (id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_activities_board_id ON activities (board_id);
CREATE INDEX IF NOT EXISTS idx_activities_actor_id ON activities (actor_id);
