-- 뷰 쿼리
-- 바인드: :1 = 스키마(OWNER) 이름, 대문자
SELECT VIEW_NAME, TEXT FROM ALL_VIEWS WHERE OWNER = :1;
