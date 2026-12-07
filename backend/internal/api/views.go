package api

import "github.com/istiyak/exam-evaluation/internal/models"

// Response views: what each caller is sent, field by field. A reply carries
// only what its page needs, so a captured request (a proxy, browser tools)
// reveals no internal ids, timestamps or other people's contact details.

// selfUser is the signed-in account as returned to its owner.
type selfUser struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

func selfView(u *models.User) selfUser {
	return selfUser{ID: u.ID, Email: u.Email, FullName: u.FullName, Role: u.Role}
}

// studentSelf is a student's own candidate record.
type studentSelf struct {
	StudentNo      string  `json:"student_no"`
	RegistrationNo *string `json:"registration_no,omitempty"`
	FullName       string  `json:"full_name"`
	Session        string  `json:"session"`
}

func studentSelfView(st *models.Student) studentSelf {
	return studentSelf{StudentNo: st.StudentNo, RegistrationNo: st.RegistrationNo, FullName: st.FullName, Session: st.Session}
}

// rosterStudent is a student as listed to a course teacher: enough to pick
// whose paper script is being entered, and no contact details or account ids.
type rosterStudent struct {
	ID        string `json:"id"`
	StudentNo string `json:"student_no"`
	FullName  string `json:"full_name"`
}

func rosterView(in []models.Student) []rosterStudent {
	out := make([]rosterStudent, 0, len(in))
	for _, st := range in {
		out = append(out, rosterStudent{ID: st.ID, StudentNo: st.StudentNo, FullName: st.FullName})
	}
	return out
}

// teachingCourse is a course as offered to its teacher for setting tests.
type teachingCourse struct {
	ID      string `json:"id"`
	Code    string `json:"code"`
	Title   string `json:"title"`
	Session string `json:"session,omitempty"`
}

func teachingView(in []models.Course) []teachingCourse {
	out := make([]teachingCourse, 0, len(in))
	for _, c := range in {
		out = append(out, teachingCourse{ID: c.ID, Code: c.Code, Title: c.Title, Session: c.Session})
	}
	return out
}

// studentResult strips a result row of the internal ids a student's own
// portal does not use.
func studentResult(r *models.ResultRow) {
	r.StudentID = ""
}
