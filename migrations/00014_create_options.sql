-- The lists that users choose from, such as professions (M2-16, DEC-122).

-- +goose Up

-- One row per option. An option without a parent is on the first level. Options
-- are never deleted, only hidden, because profiles keep using them.
CREATE TABLE options (
    id        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    list      TEXT NOT NULL CHECK (list IN ('education_level', 'field_of_study', 'profession', 'language', 'city')),
    parent_id UUID REFERENCES options (id),
    name      TEXT NOT NULL CHECK (name <> ''),
    position  INTEGER NOT NULL DEFAULT 100 CHECK (position BETWEEN 0 AND 10000), -- lower comes first
    hidden    BOOLEAN NOT NULL DEFAULT false
);
-- The same name can't be used twice in the same place, also with other capitals.
-- NULLS NOT DISTINCT makes this work on the first level too, where the parent is
-- empty: normally Postgres treats two empty values as different.
CREATE UNIQUE INDEX options_name ON options (parent_id, list, lower(name)) NULLS NOT DISTINCT;

-- The starting options. Admins change them later in the dashboard, not here.
INSERT INTO options (list, name, position) VALUES
    ('education_level', 'Below Matric', 10),
    ('education_level', 'Matric / O-Level', 20),
    ('education_level', 'Intermediate / A-Level', 30),
    ('education_level', 'Diploma', 40),
    ('education_level', 'Bachelor''s', 50),
    ('education_level', 'Master''s', 60),
    ('education_level', 'MPhil', 70),
    ('education_level', 'Doctorate', 80),
    ('education_level', 'Islamic studies (Madrasa)', 90),
    ('education_level', 'Other', 1000);

INSERT INTO options (list, name, position)
SELECT 'language', name, CASE name WHEN 'Other' THEN 1000 ELSE 100 END
FROM unnest(ARRAY[
    'Arabic', 'Balochi', 'Balti', 'Bengali', 'Brahui', 'Burushaski', 'Chinese', 'Chitrali (Khowar)', 'Dari',
    'Dutch', 'English', 'French', 'German', 'Gojri', 'Gujarati', 'Hazaragi', 'Hindi', 'Hindko', 'Indonesian',
    'Italian', 'Japanese', 'Kashmiri', 'Kohistani', 'Kurdish', 'Malay', 'Marwari', 'Memoni', 'Norwegian',
    'Pahari-Pothwari', 'Pashto', 'Persian', 'Punjabi', 'Russian', 'Saraiki', 'Shina', 'Sindhi', 'Somali',
    'Spanish', 'Swedish', 'Tamil', 'Turkish', 'Urdu', 'Uzbek', 'Wakhi', 'Other'
]) AS name;

-- The lists with two levels. Each line is a first-level option with everything
-- under it. "starting" is a temporary name for these lines, and "parents" saves
-- the first level and passes on its new IDs.
WITH starting (parent, children) AS (VALUES
    ('Agriculture and veterinary', ARRAY['Agriculture', 'Animal sciences', 'Fisheries', 'Food science', 'Forestry', 'Veterinary medicine']),
    ('Architecture and planning', ARRAY['Architecture', 'Interior design', 'Landscape architecture', 'Urban planning']),
    ('Arts and design', ARRAY['Calligraphy', 'Fashion design', 'Fine arts', 'Graphic design', 'Textile design']),
    ('Business and management', ARRAY['Business administration', 'Entrepreneurship', 'Human resources', 'International business', 'Marketing', 'Project management', 'Supply chain management']),
    ('Commerce, accounting and finance', ARRAY['Accounting', 'Actuarial science', 'Banking', 'Chartered accountancy', 'Commerce', 'Finance', 'Islamic finance']),
    ('Computer science and IT', ARRAY['Artificial intelligence', 'Computer science', 'Cyber security', 'Data science', 'Information technology', 'Software engineering']),
    ('Dentistry', ARRAY['Dental surgery (BDS)', 'Dental technology', 'Orthodontics']),
    ('Education', ARRAY['Early childhood education', 'Education management', 'Special education', 'Teacher training']),
    ('Engineering', ARRAY['Aerospace', 'Biomedical', 'Chemical', 'Civil', 'Computer', 'Electrical', 'Electronics', 'Industrial', 'Mechanical', 'Mechatronics', 'Petroleum', 'Telecommunication', 'Textile']),
    ('Health sciences', ARRAY['Medical laboratory technology', 'Nutrition and dietetics', 'Occupational therapy', 'Optometry', 'Physiotherapy', 'Public health', 'Radiography', 'Speech therapy']),
    ('Hospitality and tourism', ARRAY['Culinary arts', 'Hotel management', 'Tourism management']),
    ('Humanities', ARRAY['History', 'Pakistan studies', 'Philosophy']),
    ('Islamic studies', ARRAY['Alim / Alimah course', 'Arabic', 'Hadith', 'Hifz', 'Islamic law (Fiqh)', 'Quran and Tafsir']),
    ('Languages and literature', ARRAY['Arabic', 'English', 'Linguistics', 'Pashto', 'Persian', 'Punjabi', 'Sindhi', 'Translation', 'Urdu']),
    ('Law', ARRAY['Corporate law', 'Criminal law', 'General law (LLB)', 'International law']),
    ('Mathematics and statistics', ARRAY['Applied mathematics', 'Mathematics', 'Statistics']),
    ('Media and communication', ARRAY['Film and television', 'Journalism', 'Mass communication', 'Public relations']),
    ('Medicine', ARRAY['Cardiology', 'Dermatology', 'General medicine (MBBS)', 'Gynaecology', 'Homeopathy and Eastern medicine', 'Paediatrics', 'Psychiatry', 'Radiology', 'Surgery']),
    ('Natural sciences', ARRAY['Biochemistry', 'Biology', 'Biotechnology', 'Botany', 'Chemistry', 'Environmental science', 'Geology', 'Microbiology', 'Physics', 'Zoology']),
    ('Nursing and midwifery', ARRAY['Midwifery', 'Nursing']),
    ('Pharmacy', ARRAY['Clinical pharmacy', 'Pharmaceutical sciences', 'Pharmacy (PharmD)']),
    ('Social sciences', ARRAY['Anthropology', 'Economics', 'Gender studies', 'International relations', 'Political science', 'Psychology', 'Social work', 'Sociology']),
    ('Other', ARRAY[]::text[])
), parents AS (
    INSERT INTO options (list, name, position)
    SELECT 'field_of_study', parent, CASE parent WHEN 'Other' THEN 1000 ELSE 100 END FROM starting
    RETURNING id, name
)
INSERT INTO options (list, parent_id, name)
SELECT 'field_of_study', parents.id, child
FROM starting JOIN parents ON parents.name = starting.parent CROSS JOIN unnest(children) AS child;

-- Not in paid work comes just before "Other".
WITH starting (parent, children, position) AS (VALUES
    ('Agriculture and livestock', ARRAY['Agricultural officer', 'Farm manager', 'Farmer', 'Landowner', 'Veterinarian'], 100),
    ('Architecture and construction', ARRAY['Architect', 'Contractor', 'Draughtsperson', 'Electrician', 'Interior designer', 'Plumber', 'Quantity surveyor', 'Site supervisor'], 100),
    ('Armed forces', ARRAY['Air Force', 'Army', 'Navy', 'Paramilitary'], 100),
    ('Arts and design', ARRAY['Artist', 'Fashion designer', 'Graphic designer', 'Photographer'], 100),
    ('Aviation', ARRAY['Air traffic controller', 'Aircraft engineer', 'Cabin crew', 'Ground staff', 'Pilot'], 100),
    ('Banking, accounting and finance', ARRAY['Accountant', 'Auditor', 'Banker', 'Chartered accountant', 'Financial analyst', 'Insurance adviser', 'Tax consultant'], 100),
    ('Business owner', ARRAY['Company owner', 'Freelancer', 'Online seller', 'Shop owner', 'Trader'], 100),
    ('Civil service and government', ARRAY['Civil servant', 'Clerk', 'Diplomat', 'Government officer', 'Judge'], 100),
    ('Education', ARRAY['Education administrator', 'Lecturer', 'Principal', 'Professor', 'School teacher', 'Tutor'], 100),
    ('Engineering', ARRAY['Chemical engineer', 'Civil engineer', 'Electrical engineer', 'Electronics engineer', 'Industrial engineer', 'Mechanical engineer', 'Petroleum engineer', 'Telecom engineer'], 100),
    ('Healthcare', ARRAY['Dentist', 'Doctor', 'Laboratory technician', 'Midwife', 'Nurse', 'Nutritionist', 'Pharmacist', 'Physiotherapist', 'Psychologist', 'Surgeon'], 100),
    ('Hospitality and tourism', ARRAY['Chef', 'Hotel manager', 'Restaurant manager', 'Travel agent'], 100),
    ('Human resources and administration', ARRAY['Administrator', 'Executive assistant', 'HR manager', 'Office manager', 'Recruiter'], 100),
    ('IT', ARRAY['Cyber security specialist', 'Data scientist', 'IT support', 'Network engineer', 'Product manager', 'Software engineer', 'Software tester', 'System administrator', 'UI/UX designer', 'Web developer'], 100),
    ('Law', ARRAY['Advocate', 'Legal adviser', 'Legal assistant'], 100),
    ('Manufacturing and textile', ARRAY['Factory worker', 'Machine operator', 'Production manager', 'Quality controller', 'Tailor'], 100),
    ('Media and communication', ARRAY['Content creator', 'Editor', 'Journalist', 'Presenter', 'Public relations officer', 'Translator', 'Writer'], 100),
    ('Non-profit and social work', ARRAY['Aid worker', 'Programme manager', 'Social worker'], 100),
    ('Police and security', ARRAY['Firefighter', 'Police officer', 'Security guard'], 100),
    ('Religious services', ARRAY['Imam', 'Islamic scholar', 'Mufti', 'Quran teacher'], 100),
    ('Sales and marketing', ARRAY['Digital marketer', 'Marketing manager', 'Sales manager', 'Salesperson'], 100),
    ('Science and research', ARRAY['Laboratory scientist', 'Researcher', 'Statistician'], 100),
    ('Transport and logistics', ARRAY['Driver', 'Logistics manager', 'Merchant navy', 'Supply chain manager'], 100),
    ('Homemaker', ARRAY[]::text[], 900),
    ('Student', ARRAY[]::text[], 900),
    ('Retired', ARRAY[]::text[], 900),
    ('Not working', ARRAY[]::text[], 900),
    ('Other', ARRAY[]::text[], 1000)
), parents AS (
    INSERT INTO options (list, name, position)
    SELECT 'profession', parent, position FROM starting
    RETURNING id, name
)
INSERT INTO options (list, parent_id, name)
SELECT 'profession', parents.id, child
FROM starting JOIN parents ON parents.name = starting.parent CROSS JOIN unnest(children) AS child;

-- The first level of the cities is the country code.
WITH country AS (
    INSERT INTO options (list, name) VALUES ('city', 'PK') RETURNING id
)
INSERT INTO options (list, parent_id, name, position)
SELECT 'city', country.id, city, CASE city WHEN 'Other' THEN 1000 ELSE 100 END
FROM country CROSS JOIN unnest(ARRAY[
    -- Islamabad and Punjab
    'Islamabad', 'Ahmedpur East', 'Arifwala', 'Attock', 'Bahawalnagar', 'Bahawalpur', 'Bhakkar', 'Bhalwal',
    'Burewala', 'Chakwal', 'Chichawatni', 'Chiniot', 'Chishtian', 'Daska', 'Dera Ghazi Khan', 'Dina', 'Dinga',
    'Faisalabad', 'Fateh Jang', 'Ferozewala', 'Gojra', 'Gujar Khan', 'Gujranwala', 'Gujrat', 'Hafizabad',
    'Haroonabad', 'Hasan Abdal', 'Hasilpur', 'Jalalpur Jattan', 'Jampur', 'Jaranwala', 'Jauharabad', 'Jhang',
    'Jhelum', 'Kabirwala', 'Kamalia', 'Kamoke', 'Kasur', 'Khanewal', 'Khanpur', 'Kharian', 'Khushab',
    'Kot Addu', 'Lahore', 'Lala Musa', 'Layyah', 'Liaquatpur', 'Lodhran', 'Mandi Bahauddin', 'Mian Channu',
    'Mianwali', 'Multan', 'Muridke', 'Murree', 'Muzaffargarh', 'Nankana Sahib', 'Narowal', 'Okara',
    'Pakpattan', 'Pasrur', 'Pattoki', 'Phalia', 'Pind Dadan Khan', 'Rahim Yar Khan', 'Raiwind', 'Rajanpur',
    'Rawalpindi', 'Sadiqabad', 'Sahiwal', 'Sambrial', 'Samundri', 'Sargodha', 'Sheikhupura', 'Shorkot',
    'Sialkot', 'Talagang', 'Taunsa', 'Taxila', 'Toba Tek Singh', 'Vehari', 'Wah Cantt', 'Wazirabad',
    -- Sindh
    'Badin', 'Dadu', 'Ghotki', 'Hala', 'Hyderabad', 'Jacobabad', 'Jamshoro', 'Kandhkot', 'Karachi', 'Khairpur',
    'Kotri', 'Larkana', 'Matiari', 'Mirpur Khas', 'Mithi', 'Moro', 'Nawabshah', 'Rohri', 'Sanghar',
    'Shahdadkot', 'Shahdadpur', 'Shikarpur', 'Sukkur', 'Tando Adam', 'Tando Allahyar', 'Tando Muhammad Khan',
    'Thatta', 'Umerkot',
    -- Khyber Pakhtunkhwa
    'Abbottabad', 'Bannu', 'Batkhela', 'Battagram', 'Buner', 'Charsadda', 'Chitral', 'Dera Ismail Khan', 'Dir',
    'Hangu', 'Haripur', 'Karak', 'Kohat', 'Lakki Marwat', 'Mansehra', 'Mardan', 'Mingora', 'Nowshera',
    'Parachinar', 'Peshawar', 'Swabi', 'Tank', 'Timergara',
    -- Balochistan
    'Chaman', 'Dera Allah Yar', 'Dera Murad Jamali', 'Gwadar', 'Hub', 'Kalat', 'Khuzdar', 'Loralai', 'Mastung',
    'Nushki', 'Panjgur', 'Pishin', 'Quetta', 'Sibi', 'Turbat', 'Zhob',
    -- Azad Kashmir and Gilgit-Baltistan
    'Bagh', 'Bhimber', 'Chilas', 'Gilgit', 'Hunza', 'Kotli', 'Mirpur', 'Muzaffarabad', 'Rawalakot', 'Skardu',
    'Other'
]) AS city;

-- +goose Down
DROP TABLE options;
