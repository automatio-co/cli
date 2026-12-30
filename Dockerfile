FROM alpine:3.23
RUN apk add --no-cache ca-certificates && adduser -D -u 1000 automatio
ARG TARGETPLATFORM
COPY $TARGETPLATFORM/automatio /usr/local/bin/automatio
USER automatio
WORKDIR /work
ENTRYPOINT ["automatio"]
