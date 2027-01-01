-- 000013_fix_sinhala_zwj.up.sql
-- Adds missing Unicode Zero-Width Joiner (U+200D) in Sinhala rakaranshaya / yansaya
-- conjuncts inside garbage_fee_categories and existing businesses rows.

UPDATE garbage_fee_categories
SET sinhala_name = 'සැලූන් / රූපලාවන්‍යාගාර'
WHERE id = 9;

UPDATE garbage_fee_categories
SET sinhala_name = 'මිශ්‍ර වෙළෙඳාම'
WHERE id = 14;

UPDATE garbage_fee_categories
SET sinhala_name = 'මුද්‍රණ කටයුතු'
WHERE id = 18;

UPDATE garbage_fee_categories
SET sinhala_name = 'සාමාන්‍ය හා ජීවිත රක්ෂණ ව්‍යාපාර කටයුතු'
WHERE id = 26;

UPDATE garbage_fee_categories
SET sinhala_name = 'ලිපි ද්‍රව්‍ය අලෙවිය'
WHERE id = 29;

UPDATE businesses
SET category_sinhala_name = REPLACE(
    REPLACE(
        REPLACE(
            REPLACE(
                REPLACE(category_sinhala_name, 'මිශ්ර', 'මිශ්‍ර'),
                'මුද්රණ', 'මුද්‍රණ'
            ),
            'රූපලාවන්යාගාර', 'රූපලාවන්‍යාගාර'
        ),
        'සාමාන්ය', 'සාමාන්‍ය'
    ),
    'ව්යාපාර', 'ව්‍යාපාර'
)
WHERE category_sinhala_name ~ '(මිශ්ර|මුද්රණ|රූපලාවන්යාගාර|සාමාන්ය|ව්යාපාර)';

UPDATE businesses
SET category_sinhala_name = REPLACE(category_sinhala_name, 'ද්රව්ය', 'ද්‍රව්‍ය')
WHERE category_sinhala_name LIKE '%ද්රව්ය%';
