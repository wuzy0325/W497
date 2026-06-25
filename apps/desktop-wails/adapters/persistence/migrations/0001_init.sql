-- W497 数据库初始化脚本 (v1)
-- 表结构与 SRS-v2 §9 数据模型保持一致；细化字段类型与约束。

-- ============ 测试任务表 ============
CREATE TABLE IF NOT EXISTS task (
    id              TEXT PRIMARY KEY,
    code            TEXT NOT NULL,
    name            TEXT,
    operator        TEXT,
    dut_sn          TEXT,
    v_target        REAL NOT NULL,
    stable_eps      REAL,
    stable_keep_s   REAL,
    stable_timeout_s REAL,
    sample_window_s REAL,
    pid_kp          REAL,
    pid_ki          REAL,
    pid_kd          REAL,
    pass_threshold  REAL,
    env_p0          REAL,
    env_t0          REAL,
    env_rh0         REAL,
    start_at        TEXT,
    end_at          TEXT,
    status          TEXT NOT NULL,        -- pending/running/paused/completed/aborted
    conclusion      TEXT,                  -- pass/fail/unknown
    created_at      TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_task_created ON task(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_task_status  ON task(status);

-- ============ 点位结果表 ============
CREATE TABLE IF NOT EXISTS point_result (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id         TEXT NOT NULL,
    idx             INTEGER NOT NULL,
    angle_deg       REAL NOT NULL,
    displacement_m  REAL,
    v_calc_avg      REAL,
    v_dut_avg       REAL,
    dev_abs         REAL,
    dev_rel         REAL,
    stddev          REAL,
    sample_count    INTEGER,
    stable_state    TEXT,
    pass            INTEGER,               -- 0/1
    FOREIGN KEY(task_id) REFERENCES task(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_point_task ON point_result(task_id, idx);

-- ============ 原始采样表 ============
CREATE TABLE IF NOT EXISTS sample_raw (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    point_id        INTEGER NOT NULL,
    ts              TEXT NOT NULL,
    delta_p         REAL,
    v_calc          REAL,
    v_dut           REAL,
    env_p           REAL,
    env_t           REAL,
    env_rh          REAL,
    angle_deg       REAL,
    FOREIGN KEY(point_id) REFERENCES point_result(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_sample_point ON sample_raw(point_id, ts);

-- ============ 事件日志表 ============
CREATE TABLE IF NOT EXISTS event_log (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    ts              TEXT NOT NULL,
    source          TEXT,
    level           TEXT NOT NULL,
    message         TEXT NOT NULL,
    detail_json     TEXT
);

CREATE INDEX IF NOT EXISTS idx_event_ts    ON event_log(ts DESC);
CREATE INDEX IF NOT EXISTS idx_event_level ON event_log(level);

-- ============ 系统配置表 ============
CREATE TABLE IF NOT EXISTS config (
    key             TEXT PRIMARY KEY,
    value           TEXT,
    updated_at      TEXT
);
