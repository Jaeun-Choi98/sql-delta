-- 함수/프로시저 정의 (인자 타입이 다르면 다른 함수)
-- 바인드: $1 = 스키마 이름
SELECT p.prokind::text, p.proname, oidvectortypes(p.proargtypes), pg_get_functiondef(p.oid),
       pg_get_function_arguments(p.oid) || ' -> ' || COALESCE(pg_get_function_result(p.oid), '')
  FROM pg_proc p
  JOIN pg_namespace n ON n.oid = p.pronamespace
 WHERE n.nspname = $1 AND p.prokind IN ('f', 'p', 'w')
   AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
 ORDER BY p.proname, 3;
