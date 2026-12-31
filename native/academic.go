package native

import (
	"github.com/xiaoan17/seu-cli/internal/cli"
)

// All views retain the existing parsers' origin, path, header and response
// checks. Only the timetable detail requires an interaction. Send at most
// one click, on a single visible link with the measured text and class.
func academicScript(report string, clicked bool) string {
	const prefix = `(() => {
 if(document.querySelector('input[type="password"]')) return "login_required";
 if(document.title.trim()==="系统异常") return "application_unavailable";
 `
	const suffix = `
 return r.state==="ok"?JSON.stringify(r):"";
 })()`
	switch report {
	case "grades":
		return prefix + cli.GradesViewJS + `
 const r=gradesView({origin:gradesOrigin,path:gradesEntry,groups:gradesGroups,summaryLabels:gradesSummaryLabels});` + suffix
	case "exams":
		return prefix + cli.AcademicViewJS + `
 const r=examsView({origin:academicOrigin,path:academicEntries.exams,listPath:examsListPath,
 emptyText:examsEmptyText,termSelector:examsTermSelector,tipSelector:examsTipSelector,containerSelector:examsContainerSelector});` + suffix
	}
	entry := `const entry=timetableEntryView({origin:academicOrigin,path:academicEntries.timetable,entryText:timetableEntryText});`
	if report == "probe" {
		return prefix + cli.AcademicViewJS + entry + `
 return entry.state==="ok" ? "verified" : "";
 })()`
	}
	click := ""
	if !clicked {
		click = entry + `
 if(entry.state==="ok" && !document.querySelector(timetableTableSelector)){
   const links=[...document.querySelectorAll("a.j-row-edit")].filter(n=>n.getClientRects().length);
   if(links.length===1 && links[0].textContent.trim()===timetableEntryText){
     links[0].click();
     return "opened";
   }
 }`
	}
	return prefix + cli.AcademicViewJS + click + `
 const r=timetableDetailView({origin:academicOrigin,path:academicEntries.timetable,listPath:timetableListPath,
 tableSelector:timetableTableSelector,expected:timetableHeaders,emptyText:timetableEmptyText,
 colspan:timetableColspan,fields:timetableCourseFields});` + suffix
}
