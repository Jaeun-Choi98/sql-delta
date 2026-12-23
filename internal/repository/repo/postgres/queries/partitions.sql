-- 파티션 자식 테이블과 경계값 (마지막 컬럼이 true 면 서브파티션이 있음)
-- 바인드: $1 = 스키마 이름
SELECT p.relname, c.relname, pg_get_expr(c.relpartbound, c.oid), c.relkind = 'p'
  FROM pg_inherits i
  JOIN pg_class p ON p.oid = i.inhparent
  JOIN pg_class c ON c.oid = i.inhrelid
  JOIN pg_namespace n ON n.oid = p.relnamespace
 WHERE n.nspname = $1 AND p.relkind = 'p' AND NOT p.relispartition
 ORDER BY p.relname, c.relname;
