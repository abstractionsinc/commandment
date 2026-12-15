/* Test adapter: invoke the framework helper at the native
   Readline dispatch boundary, without clearing or replacing the edit. */
#include <errno.h>
#include <stdlib.h>
#include <stdio.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>
extern int rl_bind_keyseq(const char *, int (*)(int,int));
static int boundary(int count, int key) {
    (void) count; (void) key;
    const char *path = getenv("SHELLTEST_BOUNDARY_HELPER");
    if (!path) return 1;
    pid_t pid = fork();
    if (pid < 0) return 1;
    if (pid == 0) {
        execl(path, path, (char *)0);
        _exit(127);
    }
    int status;
    pid_t observed;
    do { observed = waitpid(pid, &status, 0); } while (observed < 0 && errno == EINTR);
    return observed != pid || !WIFEXITED(status) || WEXITSTATUS(status) != 0;
}
#ifdef SHELLTEST_PRESENTATION
/* A controlled display implementation for terminal-presentation tests.
   Use real Readline completion with the supplied production integration,
   then render the test scenario before dispatching the next native key. */
extern int rl_complete(int, int);
extern void (*rl_redisplay_function)(void);
static void keep_presentation(void) {}
static int complete_and_render(int count, int key) {
    int queries_first = getenv("SHELLTEST_PRESENTATION_QUERIES") != NULL;
    int result = queries_first ? 0 : rl_complete(count, key);
    const char *runtime = getenv("SHELLTEST_PRESENTATION_RUNTIME");
    const char *script = getenv("SHELLTEST_PRESENTATION_SCRIPT");
    if (!runtime || !script) _exit(97);
    pid_t pid = fork();
    if (pid < 0) _exit(97);
    if (pid == 0) {
        execl(runtime, runtime, "--noprofile", "--norc", script, (char *)0);
        _exit(127);
    }
    int status;
    pid_t observed;
    do { observed = waitpid(pid, &status, 0); } while (observed < 0 && errno == EINTR);
    if (observed != pid || !WIFEXITED(status) || WEXITSTATUS(status) != 0) _exit(97);
    if (queries_first) result = rl_complete(count, key);
    rl_redisplay_function = keep_presentation;
    return result;
}
#endif
/* This opt-in startup hook creates an actual pre-existing edit. The record
   observes Readline's state, independently of the controller's display. */
extern int (*rl_startup_hook)(void);
extern int rl_insert_text(const char *);
extern char *rl_line_buffer;
extern int rl_point;
static int prefill_blank(void) {
    rl_startup_hook = NULL;
    if (rl_insert_text(" ") != 1) _exit(97);
    const char *record = getenv("SHELLTEST_STARTUP_BLANK_RECORD");
    FILE *file = record ? fopen(record, "w") : NULL;
    if (!file) _exit(97);
    if (fprintf(file, "%d:%s", rl_point, rl_line_buffer) < 0 || fclose(file) != 0) _exit(97);
    return 0;
}
static int install(void *args) {
    (void) args;
    if (getenv("SHELLTEST_STARTUP_BLANK_RECORD")) rl_startup_hook = prefill_blank;
#ifdef SHELLTEST_PRESENTATION
    if (rl_bind_keyseq("\011", complete_and_render) != 0) return 1;
#endif
    return rl_bind_keyseq("\035", boundary);
}
struct builtin { char *name; int (*function)(void *); int flags;
    char *const *long_doc; const char *short_doc; char *handle; };
static char *const docs[] = {"Install the shelltest editor boundary.", NULL};
struct builtin shelltest_boundary_struct = {
    "shelltest_boundary", install, 1, docs, "shelltest_boundary", NULL
};
