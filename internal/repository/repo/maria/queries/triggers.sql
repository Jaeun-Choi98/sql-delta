-- 트리거 목록 (정의는 show_create.sql)
-- 바인드: ? = 스키마(데이터베이스) 이름
SELECT TRIGGER_NAME
FROM information_schema.TRIGGERS
WHERE TRIGGER_SCHEMA = ?;
