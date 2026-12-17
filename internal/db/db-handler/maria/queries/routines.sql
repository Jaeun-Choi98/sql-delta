-- 프로시저/함수 목록 (정의는 show_create.sql)
-- 바인드: ? = 스키마(데이터베이스) 이름
SELECT ROUTINE_NAME, ROUTINE_TYPE
  FROM information_schema.ROUTINES
 WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE IN ('PROCEDURE', 'FUNCTION');
