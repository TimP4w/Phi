FROM alpine:latest

RUN addgroup -S -g 65532 phi && adduser -S -u 65532 -G phi phi

WORKDIR /phi

COPY  dist/phi /phi/phi

RUN chmod +x /phi/phi

EXPOSE 8080

USER 65532:65532

CMD ["/phi/phi"]
