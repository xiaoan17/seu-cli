package native

import (
	"encoding/json"

	"github.com/xiaoan17/seu-cli/internal/cli"
)

// All views retain the existing parsers' origin, path, header and response
// checks. Only the timetable detail requires an interaction. Send at most
// one click, on a single visible link with the measured text and class.
// A requested term is switched through the application's own dialog.
func academicScript(report string, clicked bool, term string) string {
	const prefix = `(() => {
 if(document.querySelector('input[type="password"]')) return "login_required";
 if(document.title.trim()==="系统异常") return "application_unavailable";
 `
	const suffix = `
 return r.state==="ok"?JSON.stringify(r):(r.state?"unverified:"+r.state:"");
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
	// A requested term goes first: the application decides per term whether
	// the timetable is open, and the entry page belongs to the term in use.
	changeTerm := ""
	if term != "" {
		encoded, _ := json.Marshal(term)
		changeTerm = `
 const step=timetableSwitchTerm(` + string(encoded) + `);
 if(step!=="term_done") return step;`
	}
	// The application itself says when the term's timetable is not open for
	// query. Report that instead of clicking a row action it will refuse.
	closed := `
 if(timetableTermClosed()) return "timetable_term_not_open";`
	click := ""
	if !clicked {
		click = entry + `
 if(entry.state==="ok" && !document.querySelector(timetableTableSelector)){
   const links=[...document.querySelectorAll("a.j-row-edit")].filter(n=>n.getClientRects().length);
   if(links.length===1 && links[0].textContent.trim()===timetableEntryText){
     // The grid's own handlers swallow a native click on its way up.
     // jQuery's trigger walks its own chain and reaches the application's
     // delegated handler.
     const $=window.jQuery||window.$;
     if($){ $(links[0]).trigger("click"); } else { links[0].click(); }
     return "opened";
   }
 }`
	}
	return prefix + cli.AcademicViewJS + changeTerm + closed + click + `
 const r=timetableDetailView({origin:academicOrigin,path:academicEntries.timetable,listPath:timetableListPath,
 tableSelector:timetableTableSelector,expected:timetableHeaders,emptyText:timetableEmptyText,
 colspan:timetableColspan,fields:timetableCourseFields});` + suffix
}
