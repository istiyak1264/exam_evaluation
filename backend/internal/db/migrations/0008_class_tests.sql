-- Class tests: a course teacher sets a short test (typed question and/or an
-- uploaded question paper), students answer online (typed and/or an uploaded
-- PDF or photo), and each answer is marked by AI, by the teacher, or both.
-- These tables are separate from the double-blind script pipeline.

CREATE TABLE IF NOT EXISTS class_tests (
  id                CHAR(36) PRIMARY KEY,
  course_id         CHAR(36) NOT NULL,
  title             VARCHAR(200) NOT NULL,
  instructions      TEXT NULL,
  question_text     MEDIUMTEXT NULL,
  question_file_key VARCHAR(255) NULL,
  question_file_type VARCHAR(64) NULL,
  question_file_bytes BIGINT NULL,
  model_answer      MEDIUMTEXT NULL,
  total_marks       DECIMAL(6,2) NOT NULL DEFAULT 20.00,
  due_at            DATETIME(6) NULL,
  status            ENUM('DRAFT','OPEN','CLOSED') NOT NULL DEFAULT 'DRAFT',
  results_published TINYINT(1) NOT NULL DEFAULT 0,
  created_by        CHAR(36) NULL,
  created_at        DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at        DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  KEY class_tests_course_idx (course_id),
  CONSTRAINT class_tests_course_fk FOREIGN KEY (course_id) REFERENCES courses(id) ON DELETE CASCADE,
  CONSTRAINT class_tests_creator_fk FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS class_test_submissions (
  id                  CHAR(36) PRIMARY KEY,
  test_id             CHAR(36) NOT NULL,
  student_id          CHAR(36) NOT NULL,
  answer_text         MEDIUMTEXT NULL,
  answer_file_key     VARCHAR(255) NULL,
  answer_file_type    VARCHAR(64) NULL,
  answer_file_bytes   BIGINT NULL,
  submitted_by        CHAR(36) NULL,
  submitted_at        DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  ai_status           ENUM('NONE','PENDING','DONE','FAILED') NOT NULL DEFAULT 'NONE',
  ai_score            DECIMAL(6,2) NULL,
  ai_feedback         TEXT NULL,
  ai_flagged          TINYINT(1) NOT NULL DEFAULT 0,
  ai_error            VARCHAR(500) NULL,
  ai_model            VARCHAR(64) NULL,
  ai_evaluated_at     DATETIME(6) NULL,
  teacher_score       DECIMAL(6,2) NULL,
  teacher_feedback    TEXT NULL,
  teacher_id          CHAR(36) NULL,
  teacher_evaluated_at DATETIME(6) NULL,
  UNIQUE KEY submissions_test_student_uidx (test_id, student_id),
  KEY submissions_student_idx (student_id),
  CONSTRAINT submissions_test_fk FOREIGN KEY (test_id) REFERENCES class_tests(id) ON DELETE CASCADE,
  CONSTRAINT submissions_student_fk FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
  CONSTRAINT submissions_by_fk FOREIGN KEY (submitted_by) REFERENCES users(id) ON DELETE SET NULL,
  CONSTRAINT submissions_teacher_fk FOREIGN KEY (teacher_id) REFERENCES users(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
