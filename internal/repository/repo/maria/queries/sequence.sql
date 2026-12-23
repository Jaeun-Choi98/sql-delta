-- 시퀀스 하나의 설정 (시퀀스마다 실행)
-- 치환: %s.%s = `스키마`.`시퀀스` (식별자라 바인드 대신 문자열로 넣음)
SELECT start_value, minimum_value, maximum_value, increment, cache_size, cycle_option
FROM %s.%s;
