-- 뷰 목록 (정의는 show_create.sql)
-- 바인드: ? = 스키마(데이터베이스) 이름
SELECT TABLE_NAME
FROM information_schema.VIEWS
WHERE TABLE_SCHEMA = ?;
