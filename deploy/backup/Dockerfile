# restic (cópia cifrada e versionada) + as ferramentas do mesmo PostgreSQL do serviço db.
FROM restic/restic:0.19.1 AS restic

FROM postgres:18-alpine
COPY --from=restic /usr/bin/restic /usr/local/bin/restic
RUN apk add --no-cache tar tzdata openssh-client-default openssh-keygen
COPY backup.sh /usr/local/bin/backup
RUN chmod 755 /usr/local/bin/backup
ENTRYPOINT ["backup"]
CMD ["agenda"]
