#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/utsname.h>
#include <sys/sysinfo.h>
#include <unistd.h>

int main(void) {
    struct utsname uts;
    struct sysinfo si;
    uname(&uts);
    sysinfo(&si);

    char os_name[128] = "crabOS";
    FILE *f = fopen("/etc/os-release", "r");
    if (f) {
        char line[256];
        while (fgets(line, sizeof(line), f)) {
            if (strncmp(line, "PRETTY_NAME=", 12) == 0) {
                char *p = strchr(line, '"');
                if (p) {
                    p++;
                    char *q = strchr(p, '"');
                    if (q) *q = '\0';
                    strncpy(os_name, p, sizeof(os_name) - 1);
                    os_name[sizeof(os_name) - 1] = '\0';
                }
                break;
            }
        }
        fclose(f);
    }

    char cpu[128] = "Unknown CPU";
    f = fopen("/proc/cpuinfo", "r");
    if (f) {
        char line[256];
        while (fgets(line, sizeof(line), f)) {
            if (strncmp(line, "model name", 10) == 0) {
                char *p = strchr(line, ':');
                if (p) {
                    p += 2;
                    p[strcspn(p, "\r\n")] = '\0';
                    strncpy(cpu, p, sizeof(cpu) - 1);
                    cpu[sizeof(cpu) - 1] = '\0';
                }
                break;
            }
        }
        fclose(f);
    }

    long total_mb = (si.totalram * si.mem_unit) / (1024 * 1024);
    long free_mb = ((si.freeram + si.bufferram) * si.mem_unit) / (1024 * 1024);
    long used_mb = total_mb - free_mb;
    long up_h = si.uptime / 3600;
    long up_m = (si.uptime % 3600) / 60;

    char host[64] = "crabos";
    gethostname(host, sizeof(host));
    const char *user = getenv("USER");
    if (!user) user = "root";
    const char *shell = getenv("SHELL");
    if (!shell) shell = "/bin/sh";

    char info[10][256];
    snprintf(info[0], 256, "\033[1;36m%s@%s\033[0m", user, host);
    snprintf(info[1], 256, "------------------");
    snprintf(info[2], 256, "\033[1;37mOS:\033[0m     %s", os_name);
    snprintf(info[3], 256, "\033[1;37mKernel:\033[0m %s", uts.release);
    snprintf(info[4], 256, "\033[1;37mUptime:\033[0m %ldh %ldm", up_h, up_m);
    snprintf(info[5], 256, "\033[1;37mShell:\033[0m  %s", shell);
    snprintf(info[6], 256, "\033[1;37mCPU:\033[0m    %s", cpu);
    snprintf(info[7], 256, "\033[1;37mMemory:\033[0m %ld MiB / %ld MiB", used_mb, total_mb);
    snprintf(info[8], 256, "");
    snprintf(info[9], 256, "\033[40m   \033[41m   \033[42m   \033[43m   \033[44m   \033[45m   \033[46m   \033[47m   \033[0m");

    FILE *logo = fopen("/usr/share/crabfetch/ferris.txt", "r");
    char lbuf[512];
    for (int i = 0; i < 11; i++) {
        if (logo && fgets(lbuf, sizeof(lbuf), logo)) {
            lbuf[strcspn(lbuf, "\r\n")] = '\0';
            printf("\033[38;5;208m%s\033[0m   %s\n", lbuf, i < 10 ? info[i] : "");
        } else {
            printf("                                      %s\n", i < 10 ? info[i] : "");
        }
    }
    if (logo) fclose(logo);
    return 0;
}
