# Образ песочницы SSH-задач (курс DevOps): Ubuntu 24.04 с базовым набором,
# чтобы студент не тратил время на `apt update` и установку sudo/curl/vim.
# Шелл запускает orchestrator через docker exec (bash -l), контейнер держится
# процессом sleep infinity — ни sshd, ни ttyd внутри не нужно.
FROM ubuntu:24.04

ENV DEBIAN_FRONTEND=noninteractive \
    LANG=C.UTF-8 \
    LC_ALL=C.UTF-8

# docker-clean стирает списки пакетов после каждого apt — а нам нужна готовая
# база, чтобы `apt install` работал сразу. excludes убирает man-страницы и
# документацию из «минимального» образа; без него `man ls` пуст.
RUN rm -f /etc/apt/apt.conf.d/docker-clean /etc/dpkg/dpkg.cfg.d/excludes \
    && apt-get update \
    && apt-get install -y --no-install-recommends \
        sudo ca-certificates curl wget vim nano less htop git tmux \
        iproute2 iputils-ping net-tools dnsutils lsof strace \
        procps psmisc tree jq unzip zip file bash-completion \
        man-db manpages openssh-client \
    && apt-get install -y --reinstall --no-install-recommends \
        coreutils grep sed findutils util-linux bash tar gzip \
    # В минимальном образе /usr/bin/man — заглушка «unminimize»: возвращаем настоящий.
    && rm -f /usr/bin/man && dpkg-divert --quiet --remove --rename /usr/bin/man \
    && rm -f /var/lib/apt/lists/lock

# Контейнер запускается от root (так и работает студент), sudo оставлен как
# привычная команда из инструкций — для root она просто выполняет команду.
WORKDIR /root
CMD ["sleep", "infinity"]
