const classroomsSpace = "东南大学教室查借";
async function run() {
  const lookup = await lookupTask(classroomsSpace, "classrooms_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const pages = await task.pages();
    const page = pages[0] ?? await task.adopt((await task.tabs())[0].page);
    const request = {
      campus: input.campus ?? null,
      building: input.building ?? null,
      date: input.date ?? null,
      seats: typeof input.seats === "number" ? input.seats : null,
    };
    if (!request.date) {
      emit({ state: "date_unverified", space: task.spaceId, new_space: newSpace });
      return;
    }
    const outcome = await readClassrooms(page, request);
    emit({ ...outcome, space: task.spaceId, new_space: newSpace });
  } catch {
    emit({ state: "browser_error", space: task.spaceId, new_space: newSpace });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }
