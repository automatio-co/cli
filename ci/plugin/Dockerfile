FROM alpine:3.23
RUN apk add --no-cache ca-certificates
ARG TARGETPLATFORM
COPY $TARGETPLATFORM/automatio /usr/local/bin/automatio
COPY ci/plugin/plugin.sh /usr/local/bin/automatio-plugin
RUN chmod 755 /usr/local/bin/automatio-plugin
# Root: the workspace of a pipeline belongs to root, and the answer is written into it.
ENTRYPOINT ["/usr/local/bin/automatio-plugin"]
