-- 테이블과 시퀀스 목록, 테이블 코멘트
-- 바인드: ? = 스키마(데이터베이스) 이름
SELECT TABLE_NAME, TABLE_TYPE, TABLE_COMMENT
  FROM information_schema.TABLES
 WHERE TABLE_SCHEMA = ? AND TABLE_TYPE IN ('BASE TABLE', 'SEQUENCE');
