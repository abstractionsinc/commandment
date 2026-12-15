/* Observe the settled Readline buffer and byte point at the native boundary. */
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>

extern int rl_bind_keyseq(const char *, int (*)(int, int));
extern char *rl_line_buffer;
extern int rl_point;

static int observe(int count, int key) {
    (void)count;
    (void)key;
    const char *record = getenv("CLI_EDITOR_RECORD");
    const char *helper = getenv("SHELLTEST_BOUNDARY_HELPER");
    if (!record || !helper) return 1;
    FILE *file = fopen(record, "w");
    if (!file) return 1;
    int written = fprintf(file, "%d\n%s", rl_point, rl_line_buffer);
    if (fclose(file) != 0 || written < 0) return 1;

    pid_t pid = fork();
    if (pid < 0) return 1;
    if (pid == 0) {
        execl(helper, helper, (char *)0);
        _exit(127);
    }
    int status;
    pid_t observed;
    do {
        observed = waitpid(pid, &status, 0);
    } while (observed < 0 && errno == EINTR);
    return observed != pid || !WIFEXITED(status) || WEXITSTATUS(status) != 0;
}

static int install(void *args) {
    (void)args;
    return rl_bind_keyseq("\035", observe);
}

struct builtin {
    char *name;
    int (*function)(void *);
    int flags;
    char *const *long_doc;
    const char *short_doc;
    char *handle;
};

static char *const docs[] = {"Observe the settled native editor.", NULL};
struct builtin cli_editor_observation_struct = {
    "cli_editor_observation", install, 1, docs, "cli_editor_observation", NULL
};
