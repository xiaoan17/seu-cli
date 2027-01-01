package cli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

//go:embed browser/academic_view.js
var AcademicViewJS string

const (
	academicExamsEntry     = "https://ehall.seu.edu.cn/gsapp/sys/wdksapp/*default/index.do"
	academicTimetableEntry = "https://ehall.seu.edu.cn/gsapp/sys/kbcxappseu/*default/index.do"
)

type academicTerm struct {
	Year   string `json:"year"`
	Season string `json:"season"`
}

type academicExam struct {
	Kind       string `json:"kind"`
	CourseName string `json:"course_name"`
	CourseCode string `json:"course_code,omitempty"`
	Date       string `json:"date,omitempty"`
	Time       string `json:"time,omitempty"`
	Location   string `json:"location,omitempty"`
	Campus     string `json:"campus,omitempty"`
	Seat       string `json:"seat,omitempty"`
}

// The reply is decoded strictly: a field the script was not asked for (a name,
// a student row, a link) makes the whole result unverifiable.
type academicExamsReply struct {
	State string          `json:"state"`
	Entry string          `json:"entry"`
	Scope string          `json:"scope"`
	Term  academicTerm    `json:"term"`
	Empty bool            `json:"empty"`
	Exams []academicExam  `json:"exams"`
	Space json.RawMessage `json:"space"`
}

// One displayed course row: the eleven columns of the measured header, in
// order. Only what the cell shows is carried over; no identifier and no link.
type academicCourse struct {
	YearTerm   string `json:"year_term"`
	CourseCode string `json:"course_code"`
	CourseName string `json:"course_name"`
	ClassName  string `json:"class_name"`
	Campus     string `json:"campus"`
	Department string `json:"department"`
	Mode       string `json:"mode"`
	Teacher    string `json:"teacher"`
	Enrollment string `json:"enrollment"`
	Schedule   string `json:"schedule"`
	Remark     string `json:"remark"`
}

// A course the school has not generated a timetable for: the two columns the
// application itself shows.
type academicPendingCourse struct {
	CourseCode string `json:"course_code"`
	CourseName string `json:"course_name"`
}

// The timetable reply carries no term: the term is never inferred from the page
// body. With an explicit --term the page's own term must be the one asked for.
type academicTimetableReply struct {
	State   string                  `json:"state"`
	Entry   string                  `json:"entry"`
	Scope   string                  `json:"scope"`
	Headers []string                `json:"headers"`
	Empty   bool                    `json:"empty"`
	Courses []academicCourse        `json:"courses"`
	Pending []academicPendingCourse `json:"pending"`
	Term    *academicTerm           `json:"term"`
	Space   json.RawMessage         `json:"space"`
}

// The measured fixed header of the detail table, in order.
var academicTimetableHeaders = []string{
	"学年学期", "课程代码", "课程名称", "班级名称", "校区", "开课单位",
	"上课方式", "任课教师", "上课人数", "上课时间地点", "备注",
}

func decodeAcademicReply(reply browserReply, target any) error {
	encoded, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func validAcademicTerm(term academicTerm) bool {
	return validAcademicYear(term.Year) == nil && strings.TrimSpace(term.Season) != ""
}

// compactTerm drops the spacing so that the same term compares equal however
// the page or the caller wrote it.
func compactTerm(label string) string { return strings.Join(strings.Fields(label), "") }

// termLabel rebuilds the page's wording of a term.
func termLabel(term academicTerm) string { return term.Year + "学年 " + term.Season }

// validTermLabel accepts 2026-2027学年 秋季 and nothing looser.
func validTermLabel(label string) bool {
	year, season, ok := strings.Cut(compactTerm(label), "学年")
	if !ok || len(year) != 9 || year[4] != '-' || season == "" {
		return false
	}
	for i := range 9 {
		if i != 4 && (year[i] < '0' || year[i] > '9') {
			return false
		}
	}
	return true
}

func decodeAcademicExams(reply browserReply) (academicExamsReply, error) {
	var decoded academicExamsReply
	unverifiable := errors.New("研究生考试安排结果无法核验。")
	if err := decodeAcademicReply(reply, &decoded); err != nil {
		return decoded, unverifiable
	}
	if decoded.State != "ok" || decoded.Entry != academicExamsEntry || decoded.Scope != "current_term" {
		return decoded, unverifiable
	}
	if !validAcademicTerm(decoded.Term) || decoded.Exams == nil || decoded.Empty != (len(decoded.Exams) == 0) {
		return decoded, unverifiable
	}
	for _, exam := range decoded.Exams {
		if strings.TrimSpace(exam.CourseName) == "" || (exam.Kind != "exam" && exam.Kind != "assessment") {
			return decoded, unverifiable
		}
	}
	return decoded, nil
}

func decodeAcademicTimetable(reply browserReply, requestedTerm string) (academicTimetableReply, error) {
	var decoded academicTimetableReply
	unverifiable := errors.New("研究生课表结果无法核验。")
	if err := decodeAcademicReply(reply, &decoded); err != nil {
		return decoded, unverifiable
	}
	if decoded.State != "ok" || decoded.Entry != academicTimetableEntry || decoded.Scope != "course_table_headers" {
		return decoded, unverifiable
	}
	if decoded.Term != nil && !validAcademicTerm(*decoded.Term) {
		return decoded, unverifiable
	}
	if requestedTerm != "" && (decoded.Term == nil || compactTerm(termLabel(*decoded.Term)) != compactTerm(requestedTerm)) {
		return decoded, unverifiable
	}
	if !slices.Equal(decoded.Headers, academicTimetableHeaders) {
		return decoded, unverifiable
	}
	for _, pending := range decoded.Pending {
		if strings.TrimSpace(pending.CourseName) == "" {
			return decoded, unverifiable
		}
	}
	if decoded.Courses == nil || decoded.Empty != (len(decoded.Courses) == 0) {
		return decoded, unverifiable
	}
	for _, course := range decoded.Courses {
		if strings.TrimSpace(course.CourseName) == "" {
			return decoded, unverifiable
		}
	}
	return decoded, nil
}
