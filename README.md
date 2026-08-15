# shield

盾构掘进管理台账。一台盾构机上一段线路,从那里一环一环往前推:掘进、拼装管片、
背后注浆、复测环的落点。台账记下每一个成环、注浆量、环偏离设计轴线多少、刀盘还剩
多少寿命。零第三方依赖,只用标准库。

## 领域模型

- **盾构机(machine)**:一台机器,有开挖直径、适配的地层、刀盘已运行小时数。刀盘寿命
  600 小时,到点必须换刀;停机的机器不能上线。
- **区段(reach)**:线路上的一段,有地层(软土/复合/岩层)、环数、覆土厚度。覆土低于
  6 米不允许掘进;受限区段穿越敏感物,要额外核查。
- **掘进(drive)**:一台机器在一个区段上的一次推进,状态为 `open` / `paused` / `closed`。
- **工序(stage)**:一个环固定五道,顺序为测量放样 → 掘进 → 拼装 → 注浆 → 复测。
- **成环(ring)**:一个完成的环,记管片片数、注浆量、偏差、耗时。偏差绝对值超过 30 mm
  即超限。
- **管片(segment)**:场地里的衬砌管片,按直径与每环片数配料。
- **班次(shift)**:三班倒的排班与人数。

## 包结构

| 包 | 职责 |
|---|---|
| `internal/errs` | 带错误码的失败类型,`errors.Is` / `errors.As` 友好 |
| `internal/model` | 盾构机、区段、掘进、成环、管片、班次等实体 |
| `internal/store` | 内存存储,带过滤查询与掘进编号发号 |
| `internal/drive` | 开工、成环、暂停恢复、作业排序 |
| `internal/tally` | 按偏差区间与按地层两个口径汇总成环 |
| `internal/brief` | 班前简报,内嵌机器与区段,直接读它们的提升方法 |
| `internal/sweep` | 并发扫一遍成环记录,挑出需要复核的环 |
| `internal/probe` | 在调用方的 context 下跑地层核查 |
| `internal/report` | 总览、机台、料场、地层、区段、队列 |
| `internal/api` | HTTP 接口与错误码到状态码的映射 |
| `internal/seed` | 演示数据集 |
| `cmd/shield` | 命令行与 HTTP 服务入口 |

## 命令行

```
shield <command> [flags]

serve       启动 HTTP 服务(默认 127.0.0.1:8770)
overview    打印全站总体状况
machines    打印盾构机与刀盘状态
segments    打印料场管片
reaches     打印线路区段,支持 -ground
shifts      打印排班,支持 -hour
drives      打印掘进,支持 -state
rings       打印某条掘进的成环,-drive 指定
deviation   打印某条掘进的偏差区间,-drive / -width
grounds     按地层汇总
brief       打印某条掘进的班前简报,-drive 指定
sweep       打印需要复核的环,-drive 可选
queue       打印在掘作业顺序
version     打印版本
```

例:

```sh
go run ./cmd/shield overview
go run ./cmd/shield deviation -drive DR-0002 -width 20
go run ./cmd/shield sweep
```

## HTTP 接口

| 方法与路径 | 说明 |
|---|---|
| `GET /healthz` | 存活探针 |
| `GET /api/machines` `/api/segments` `/api/shifts` | 机台、管片、排班 |
| `GET /api/reaches` | 区段,支持 `ground` / `restricted` |
| `GET /api/drives` | 掘进,支持 `machine_id` / `reach_id` / `state` |
| `GET /api/drives/{id}` | 单条掘进 |
| `GET /api/drives/{id}/brief` | 班前简报 |
| `GET /api/drives/{id}/rings` | 成环列表 |
| `GET /api/drives/{id}/rings/{number}` | 单个成环 |
| `GET /api/drives/{id}/deviations` | 偏差区间,支持 `width` |
| `GET /api/drives/{id}/sweep` | 复核扫描 |
| `POST /api/machines/{id}/drives` | 开工,请求体 `{"reach_id":"..."}` |
| `POST /api/drives/{id}/rings` | 推进一个环 |
| `POST /api/drives/{id}/pause` `/resume` | 暂停与恢复 |
| `POST /api/drives/{id}/probe` | 地层核查,请求体 `{"rings":n}` |
| `GET /api/report/overview` `/machines` `/yard` `/grounds` `/reaches` `/queue` `/briefs` `/sweep` | 报表 |

失败统一返回 `{"code":"...","detail":"..."}`。状态码由 `api.StatusFor` 映射:
未找到 404,冲突 409,不符合业务前提 422,请求有误 400,调用方放弃 408,忙 503。

地层核查跑在请求自己的 context 下,客户端断开即中止。

## 本地构建与检查

```sh
gofmt -l .
go vet ./...
go test ./... -count=1
go build ./...
```

## 容器

```sh
docker build --target verify -t shield-verify .
docker build --target runtime -t shield .
docker run --rm -p 8770:8770 shield
docker run --rm shield overview
```

`verify` 阶段在构建镜像里跑 `go vet` 和 `go test`,`runtime` 阶段是 `scratch` 上的
静态二进制,以非 root 用户 `65532:65532` 运行。
