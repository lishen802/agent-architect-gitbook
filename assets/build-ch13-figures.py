"""第 13 章插图：图 13-1 拆分前的检验；图 13-2 三种协作拓扑；图 13-3 报告经系统校验进入证据账本。"""
from figlib import Figure, KINDS, SUB, MUTED, text_width


def diamond(f, cx, cy, w, h, s, size=18):
    """判断节点：菱形，配色与“代码校验与策略”一致。"""
    fill, stroke, ink, _ = KINDS['code']
    f.mark('code')
    f.raw(f'<polygon points="{cx},{cy - h / 2} {cx + w / 2},{cy} {cx},{cy + h / 2} {cx - w / 2},{cy}" '
          f'fill="{fill}" stroke="{stroke}" stroke-width="1.5" filter="url(#sh)"/>')
    assert text_width(s, size, '600') < w * 0.62, f'判断节点文字过宽：{s}'
    f.text(cx, cy + size * 0.36, s, size, '#1e293b', '600', 'middle')
    return dict(cx=cx, cy=cy, l=cx - w / 2, r=cx + w / 2, t=cy - h / 2, b=cy + h / 2)


def split_decision():
    f = Figure(1000, 830, '图 13-1 拆分前的检验',
               '从单个执行循环出发，依次回答三个问题。第一，是否需要隔离权限或数据：是，就按权限边界拆分执行单元，'
               '各自授权，只交回结论与引用，例如读取客户交易明细。第二，子任务是否相互独立：否，就保留单个执行循环，'
               '专门知识写进工具说明，例如看到 O1 才决定下一步查什么。第三，每个子任务是否需要动态探索：否，就用程序扇出并行调用，'
               '属于预定义工作流，例如告警的四项必查事实；是，才由编排者委派子智能体，采用集中调度，例如大面积故障时逐个服务调查。'
               '所有出口都要在同一任务集、同一预算下与更简单的方案对照。',
               label='图 13-1｜拆分前的检验：先找必须拆的理由，再找值得拆的理由，最后用对照实验确认')
    CX = 300
    start = f.card(CX - 170, 76, 340, '候选：拆成多个智能体', ['从单个执行循环出发比较'], kind='neutral', h=72, tsize=19)
    DW, DH = 340, 92
    d1 = diamond(f, CX, 230, DW, DH, '需要隔离权限或数据？')
    d2 = diamond(f, CX, 362, DW, DH, '子任务相互独立吗？')
    d3 = diamond(f, CX, 494, DW, DH, '每个子任务要动态探索？')
    sub = f.card(CX - 170, 590, 340, '编排者委派子智能体', ['模式 5，集中调度（13.2 节）', '例：大面积故障逐个服务调查'],
                 kind='model', h=96, tsize=19)
    RX, RW = 560, 404
    outs = [(d1, '按权限边界拆分执行单元', ['各自授权，只交回结论与引用', '例：读取客户交易明细'], 'code'),
            (d2, '保留单个执行循环', ['第 10 章；专门知识写进工具说明', '例：看到 O1 才决定下一步查什么'], 'model'),
            (d3, '程序扇出并行调用', ['模式 4，预定义工作流', '例：告警的四项必查事实'], 'code')]
    GY = 156
    f.group(RX - 16, GY, RW + 32, outs[-1][0]['cy'] + 48 + 22 - GY, '提前结束的出口', kind='state')
    cards = []
    for d, t, l, k in outs:
        c = f.card(RX, d['cy'] - 48, RW, t, l, kind=k, h=96, tsize=19, align='left')
        cards.append(c)
    assert cards[0]['y'] > GY + 18, '第一张出口卡片要避开分组标签'
    # 主干：开始 → 判断 1 → 判断 2 → 判断 3 → 子智能体
    f.arrow((CX, start['b'] + 4), (CX, d1['t'] - 6), style='main', towards=(CX, d1['cy']))
    for a, b, lab in ((d1, d2, '否'), (d2, d3, '是'), (d3, sub, '是')):
        ty = b['t'] if 't' in b else b['y']
        f.arrow((CX, a['b'] + 4), (CX, ty - 6), style='main', towards=(CX, b['cy']))
        f.pill(CX + 14, (a['b'] + ty) / 2 + 6, lab, anchor='start')
    # 右侧出口
    for (d, _, _, k), c, lab in zip(outs, cards, ('是', '否', '否')):
        f.arrow((d['r'] + 4, d['cy']), (RX - 8, d['cy']), style='main', towards=(c['cx'], c['cy']))
        f.pill((d['r'] + RX - 24) / 2, d['cy'] - 16, lab)
        assert RX - 8 - (d['r'] + 4) > 40, '出口箭头过短'
    # 对照实验
    BY = 728
    bar = f.card(36, BY, 928, '所有出口：同一任务集、同一预算，与更简单的方案对照（13.4 节）', [], kind='state', h=52, tsize=19)
    f.arrow((CX, sub['b'] + 4), (CX, BY - 8), style='flow', towards=(CX, bar['cy']))
    gx = RX + RW / 2
    gb = outs[-1][0]['cy'] + 48 + 22
    f.arrow((gx, gb + 4), (gx, BY - 8), style='flow', towards=(gx, bar['cy']))
    assert sub['b'] + 4 + 12 < BY - 8 and gb + 16 < BY - 8
    f.legend(36, 812, ['model', 'code', 'state'], extra=[('main', '判断路径'), ('flow', '进入对照')])
    f.save('13-split-decision.svg')


def topologies():
    f = Figure(1000, 680, '图 13-2 三种协作拓扑',
               '三栏并列。集中调度：编排者拥有任务，规则由代码执行，向三个子智能体发出委派，子智能体交回报告；'
               '任务归属始终在编排者，完成条件是委派全部到达终态或到期，主要风险是编排者成为瓶颈、拆分遗漏或重复。'
               '任务交接：分诊智能体把任务交给专家 A，再交给专家 B，同一时刻只有一个智能体在工作；专家 B 可能把任务交回 A，形成来回交接；'
               '任务归属随交接转移，完成由当前拥有者判断并设交接次数上限。事件驱动：三个智能体向共享的事件与看板发布、从中订阅，没有中心；'
               '每个事件各自归属，需要单独的完成判定者，主要风险是难以判断完成和定位错误。',
               label='图 13-2｜三种协作拓扑：差别在于任务归谁、完成由谁判断')
    PW, PY, PH = 296, 92, 470
    xs = [36, 352, 668]
    names = ['集中调度', '任务交接', '事件驱动']
    for x, n in zip(xs, names):
        f.group(x, PY, PW, PH, n, kind='state')
    notes = [['归属：编排者始终拥有', '完成：委派全部到终态', '风险：编排者成为瓶颈'],
             ['归属：随交接转移', '完成：当前拥有者判断', '风险：来回交接、无限循环'],
             ['归属：每个事件各自归属', '完成：需单独的判定者', '风险：难判断完成与定位']]
    NY = PY + PH - 136
    for x, lines in zip(xs, notes):
        f.card(x + 14, NY, PW - 28, None, lines, kind='neutral', h=118, shadow=False, align='left', lsize=17)
    # 1 集中调度
    x = xs[0]
    co = f.card(x + 24, PY + 34, PW - 48, '编排者', ['拥有任务，规则由代码执行'], kind='code', h=72, tsize=19, pad=10)
    WW, WG = 80, 14
    wx0 = x + (PW - (3 * WW + 2 * WG)) / 2
    WY = PY + 196
    workers = [f.card(wx0 + i * (WW + WG), WY, WW, f'B{i + 1}', ['子智能体'], kind='model', h=68, tsize=18, pad=6,
                      shadow=False) for i in range(3)]
    for i, w in enumerate(workers):
        dx = w['cx'] - 10
        ux = w['cx'] + 10
        f.arrow((dx, co['b'] + 4), (dx, w['y'] - 8), style='main', towards=(dx, w['cy']))
        f.arrow((ux, w['y'] - 4), (ux, co['b'] + 8), style='loop', towards=(ux, co['cy']))
    assert WY + 68 + 16 < NY
    # 2 任务交接
    x = xs[1]
    cw = 170
    tri = f.card(x + 20, PY + 30, cw, '分诊', ['当前拥有者'], kind='model', h=66, tsize=18, shadow=False)
    ea = f.card(x + 20, PY + 130, cw, '专家 A', ['接手后拥有'], kind='model', h=66, tsize=18, shadow=False)
    eb = f.card(x + 20, PY + 230, cw, '专家 B', ['正在工作的一个'], kind='model', h=66, tsize=18, shadow=False, strong=True)
    for a, b in ((tri, ea), (ea, eb)):
        f.arrow((a['cx'], a['b'] + 4), (a['cx'], b['y'] - 8), style='main', towards=(b['cx'], b['cy']))
        f.pill(a['cx'] + 12, (a['b'] + b['y']) / 2 + 6, '交接', anchor='start')
    rx = x + 20 + cw + 40
    f.arrow((eb['r'] + 4, eb['cy']), (rx, eb['cy']), (rx, ea['cy']), (ea['r'] + 8, ea['cy']), style='fail', rounded=8,
            towards=(ea['cx'], ea['cy']))
    f.text(rx - 4, eb['b'] + 26, '来回交接', 17, '#b91c1c', anchor='middle')
    assert rx + 30 < x + PW and eb['b'] + 30 < NY
    # 3 事件驱动
    x = xs[2]
    ag = [f.card(x + (PW - (3 * WW + 2 * WG)) / 2 + i * (WW + WG), PY + 34, WW, f'智能体{i + 1}', [], kind='model', h=48,
                 tsize=17, pad=4, shadow=False) for i in range(3)]
    board = f.card(x + 20, PY + 180, PW - 40, '共享事件与看板', ['没有中心，各自决定何时行动'], kind='state', h=72, tsize=18, pad=10)
    for a in ag:
        dx, ux = a['cx'] - 10, a['cx'] + 10
        f.arrow((dx, a['b'] + 4), (dx, board['y'] - 8), style='main', towards=(dx, board['cy']))
        f.arrow((ux, board['y'] - 4), (ux, a['b'] + 8), style='loop', towards=(ux, a['cy']))
    q = f.card(x + 60, board['b'] + 16, PW - 120, '谁判断完成？', [], kind='risk', h=40, tsize=17, shadow=False, dashed=True)
    assert q['b'] + 10 < NY
    f.legend(36, 606, ['code', 'model', 'state', 'risk'])
    f.legend(36, 644, [], extra=[('main', '委派、交接或发布'), ('loop', '报告或订阅'), ('fail', '来回交接')], neutral=False)
    f.save('13-topologies.svg')


def evidence_ledger():
    f = Figure(1000, 760, '图 13-3 报告经系统校验进入证据账本',
               '左侧三个子智能体（日志、发布、依赖）各自交回报告，报告包含观察与发现。中间是编排者接收报告时的五项核对：'
               '尝试编号（旧尝试忽略，重复原样返回）、截止时间（过期记为超时）、只读（带写操作提议整份拒收）、'
               '范围与格式（状态合法，工具在委派内，引用唯一）、预算（调用次数与观察条数都不超过上限）。任何一项不通过，整份报告被拒收，委派记为被拒收，账本不变，'
               '可以重派一次、尝试编号加一。全部通过后，观察按来源合并进证据账本，同一来源只记一条并注明被哪些委派看到；'
               '发现只有引用了同一报告内的观察才进入账本。结论由代码从账本计算：按不同来源计数，有争议、已反驳、不完整、已支持、证据不足依次判断。'
               '结论与证据交给值班人员；只有“已支持”才可以由任务拥有者请求回滚审批，走第 12 章的流程。',
               label='图 13-3｜报告经系统校验进入证据账本：子智能体只交报告，共享事实只有一个写入口')
    LX, LW = 36, 196
    subs = [('日志智能体', 'B1：指标、日志'), ('发布智能体', 'B2：发布、版本差异'), ('依赖智能体', 'B3：依赖健康')]
    SY, SH, SG = 104, 76, 22
    sc = [f.card(LX, SY + i * (SH + SG), LW, t, [l], kind='model', h=SH, tsize=18, pad=10) for i, (t, l) in enumerate(subs)]
    CXL, CW = 272, 330
    chk = f.card(CXL, 92, CW, '编排者的五项核对', ['1 尝试编号：旧的忽略，重复原样返回', '2 截止时间：过期记为超时', '3 只读：带写操作提议整份拒收',
                                              '4 范围与格式：状态、工具、引用唯一', '5 预算：调用次数与观察条数'],
                 kind='code', h=sc[-1]['b'] - 92 + 12, tsize=19, align='left', pad=16)
    for c in sc:
        f.arrow((c['r'] + 4, c['cy']), (CXL - 8, c['cy']), style='main', towards=(chk['cx'], chk['cy']))
    rej = f.card(CXL + 20, chk['b'] + 64, CW - 40, '整份拒收，账本不变', ['委派记为被拒收'], kind='risk', h=72, tsize=19)
    f.arrow((chk['cx'], chk['b'] + 4), (chk['cx'], rej['y'] - 8), style='fail', towards=(rej['cx'], rej['cy']))
    f.pill(chk['cx'] + 12, (chk['b'] + rej['y']) / 2 + 6, '任一项不通过', color='#dc2626', anchor='start')
    # 重派回到子智能体
    lx = sc[-1]['cx']
    f.arrow((rej['x'] - 4, rej['cy']), (lx, rej['cy']), (lx, sc[-1]['b'] + 8), style='loop', rounded=10,
            towards=(lx, sc[-1]['cy']))
    f.pill((lx + rej['x']) / 2 + 10, rej['cy'] - 16, '重派，尝试 +1')
    # 证据账本
    RX, RW = 716, 248
    led = f.card(RX, 92, RW, '证据账本（按来源）', ['E1 指标：按实例错误率', 'E2 日志：ledger 超时', 'E3 发布记录：B1、B2',
                                              'E4 版本差异', 'E5 依赖：ledger 健康'],
                 kind='state', h=chk['h'], tsize=19, align='left', pad=14)
    f.arrow((chk['r'] + 4, chk['cy']), (RX - 8, chk['cy']), style='ok', towards=(led['cx'], led['cy']))
    f.pill((chk['r'] + RX) / 2, chk['cy'] - 16, '通过', color='#0f766e')
    f.text((chk['r'] + RX) / 2, chk['cy'] + 30, '按来源合并', 17, SUB, anchor='middle')
    assert text_width('按来源合并', 17) < RX - chk['r'] - 16
    # 结论与交付
    ass = f.card(RX - 40, led['b'] + 64, RW + 40, '结论由代码计算', ['按不同来源计数，至少 2 个', '有争议优先，缺失记为不完整'],
                 kind='code', h=96, tsize=19, align='left', pad=14)
    f.arrow((led['cx'], led['b'] + 4), (led['cx'], ass['y'] - 8), style='main', towards=(led['cx'], ass['cy']))
    hum = f.card(RX - 40, ass['b'] + 52, RW + 40, '值班人员', ['结论与证据一起呈现', '已支持才可请求回滚审批'], kind='human', h=96, tsize=19,
                 align='left', pad=14)
    f.arrow((ass['cx'], ass['b'] + 4), (ass['cx'], hum['y'] - 8), style='main', towards=(ass['cx'], hum['cy']))
    # 发现的引用规则
    note = f.card(CXL, rej['b'] + 40, CW, '发现只能引用本报告的观察', ['引用不存在或为空：丢弃该发现', '观察本身仍进入账本'], kind='code',
                  h=96, tsize=18, align='left', pad=16, dashed=True, shadow=False)
    assert note['b'] < 700 and hum['b'] < 700 and rej['x'] - 4 - lx > 30
    f.legend(36, 736, ['model', 'code', 'state', 'human', 'risk'], extra=[('main', '流程'), ('fail', '拒收'), ('loop', '重派')])
    f.save('13-evidence-ledger.svg')


if __name__ == '__main__':
    split_decision()
    topologies()
    evidence_ledger()
