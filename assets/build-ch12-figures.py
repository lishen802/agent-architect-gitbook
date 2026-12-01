"""第 12 章插图：图 12-1 恢复边界；图 12-2 审批记录的绑定与生命周期；图 12-3 结果不明时的核对流程。"""
from figlib import Figure, KINDS, SUB, MUTED, text_width


def bracket(f, x0, x1, y, h=12):
    """在 y 处画一个开口向上的括号，标出下方说明覆盖的步骤范围。"""
    f.raw(f'<path d="M{x0},{y - h} L{x0},{y} L{x1},{y} L{x1},{y - h}" stroke="{MUTED}" stroke-width="1.6" fill="none"/>')


def diamond(f, cx, cy, w, h, s, size=18):
    """判断节点：菱形，配色与“代码校验与策略”一致。"""
    fill, stroke, ink, _ = KINDS['code']
    f.mark('code')
    f.raw(f'<polygon points="{cx},{cy - h / 2} {cx + w / 2},{cy} {cx},{cy + h / 2} {cx - w / 2},{cy}" '
          f'fill="{fill}" stroke="{stroke}" stroke-width="1.5" filter="url(#sh)"/>')
    assert text_width(s, size, '600') < w * 0.62, f'判断节点文字过宽：{s}'
    f.text(cx, cy + size * 0.36, s, size, '#1e293b', '600', 'middle')
    return dict(cx=cx, cy=cy, l=cx - w / 2, r=cx + w / 2, t=cy - h / 2, b=cy + h / 2)


def recovery_boundary():
    f = Figure(1000, 640, '图 12-1 恢复边界',
               '一次需要审批的写操作分六步：请求审批（模型提议一次，动作与证据写入任务记录）、等待决定（不占执行器，决定写入记录）、'
               '领取并复核（令牌加一，复核条件）、登记操作号（先写入记录，批准被消耗）、发出请求（离开进程，由下游执行）、写回并验收。'
               '中间一条线是任务记录的提交：除“发出请求”外每一步都有一次提交，登记操作号与写回结果之间是结果不明的窗口。'
               '下方三段说明进程在不同位置退出时的恢复做法：登记之前退出，从记录继续，已有批准就重新复核条件再登记，不重新调用模型；'
               '已登记未写回，按操作号查询下游，支持幂等键时用同一操作号重发，都不支持时交给人工核对；已写回，结果已知，直接验收。',
               label='图 12-1｜恢复边界：进程在哪里退出，决定恢复时继续、核对还是交给人工')
    steps = [('请求审批', ['模型提议一次', '动作证据落盘'], 'model'),
             ('等待决定', ['不占执行器', '决定落盘'], 'human'),
             ('领取并复核', ['令牌加一', '条件仍成立'], 'code'),
             ('登记操作号', ['op-1 先落盘', '批准被消耗'], 'state'),
             ('发出请求', ['离开进程', '下游执行'], 'external'),
             ('写回并验收', ['结果与来源', '写入记录'], 'code')]
    W, G, X0, Y = 134, 26, 33, 92
    cs = []
    for i, (t, l, k) in enumerate(steps):
        c = f.card(X0 + i * (W + G), Y, W, t, l, kind=k, h=104, tsize=19, pad=10)
        f.badge(c['x'] + 2, c['y'] + 2, i + 1, k)
        cs.append(c)
    assert cs[-1]['r'] <= 968
    for a, b in zip(cs, cs[1:]):
        f.arrow((a['r'] + 3, a['cy']), (b['x'] - 6, b['cy']), style='main', towards=(b['cx'], b['cy']))
    # 任务记录的提交线
    LY = 262
    f.text(X0, LY + 32, '任务记录的提交（圆点）', 17, SUB, '600')
    f.raw(f'<path d="M{X0},{LY} L{cs[-1]["r"]},{LY}" stroke="{KINDS["state"][1]}" stroke-width="3"/>')
    for i, c in enumerate(cs):
        if i == 4:
            continue
        f.raw(f'<path d="M{c["cx"]},{c["b"] + 4} L{c["cx"]},{LY - 8}" stroke="{MUTED}" stroke-width="1.5" stroke-dasharray="3 4"/>')
        f.raw(f'<circle cx="{c["cx"]}" cy="{LY}" r="8" fill="#ffffff" stroke="{KINDS["state"][2]}" stroke-width="2.5"/>')
    # 结果不明的窗口：从登记的提交点到写回的提交点
    wx0, wx1 = cs[3]['cx'] + 12, cs[5]['cx'] - 12
    f.raw(f'<rect x="{wx0}" y="{LY - 7}" width="{wx1 - wx0}" height="14" rx="7" fill="#fecaca" stroke="#f87171" stroke-width="1.2"/>')
    f.pill((wx0 + wx1) / 2, LY + 36, '结果不明的窗口：多写一次记录也消除不了', color='#b91c1c', bg='#fef2f2', border='#f87171')
    assert text_width('结果不明的窗口：多写一次记录也消除不了', 17) / 2 + 8 < cs[5]['r'] - (wx0 + wx1) / 2, '窗口说明超出右边界'
    # 三段恢复做法
    ZY, BY = 350, 322
    za = f.card(cs[0]['x'], ZY, cs[2]['r'] - cs[0]['x'], '退出在登记操作号之前',
                ['从任务记录继续，不依赖进程内存', '已有批准：重新复核条件后再登记', '已有提议：读取记录，不重新调用模型'],
                kind='code', h=150, tsize=19, align='left')
    zb = f.card(cs[3]['x'], ZY, cs[4]['r'] - cs[3]['x'], '已登记、未写回：结果不明',
                ['按操作号查询下游', '支持幂等键：同一操作号重发', '都不支持：交给人工核对'],
                kind='risk', h=150, tsize=19, align='left')
    zc = f.card(cs[5]['x'], ZY, W, '已写回', ['结果已知', '直接验收'], kind='external', h=150, tsize=19, pad=10)
    for z, a, b in ((za, cs[0], cs[2]), (zb, cs[3], cs[4]), (zc, cs[5], cs[5])):
        bracket(f, a['x'] + 6, b['r'] - 6, BY)
    assert LY + 36 + 10 < BY - 12, '窗口说明与括号之间要留出间距'
    f.text(X0, 548, '恢复读取的是记录和下游的查询结果；只有出现新证据、旧请求作废时，才重新调用模型提出新的动作。',
           17, SUB, maxw=934)
    f.legend(X0, 596, ['model', 'human', 'code', 'state', 'external', 'risk'])
    f.save('12-recovery-boundary.svg')


def approval_lifecycle():
    f = Figure(1000, 930, '图 12-2 审批记录的绑定与生命周期',
               '左侧是审批记录绑定的六项内容：动作签名（工具与参数，键序固定）、证据编号与版本、执行前复核的条件、提出者与发起人（二者都不能批准）、'
               '可批准的人（名单内的负责人与值班人员）、提醒截止与执行三个期限。右侧是审批记录的状态：待审批经过决定的四项核对（名单内且非本人、截止前、'
               '卡片签名与证据版本一致、决定编号去重）变为已批准；已批准经过执行前的五项核对（执行期限内、证据版本未变、条件仍成立、签名一致、'
               '是当前请求且只用一次）后登记操作号，变为已消耗。待审批还可能被拒绝、过期、随任务取消而撤回，或被新证据取代；'
               '已批准在使用前遇到新证据或新的请求，同样被取代；执行器领取到批准已被取代的任务，按新证据重新判断并请求审批。'
               '执行期限已过、条件变化或任务交接时，批准作废，任务交给人工；任务验收时仍未使用的批准也作废。'
               '同一决定编号重复投递时返回首次结果，不再写入。',
               label='图 12-2｜审批记录的绑定与生命周期：批准的是一个具体动作，只能使用一次')
    # 左：绑定内容
    GX, GY, GW = 36, 100, 332
    binds = [('动作签名', '工具与参数，键序固定'), ('证据', '编号 O1—O5，证据版本 5'),
             ('复核条件', '灰度仍是 v1.8.3'), ('提出者与发起人', '二者都不能批准'),
             ('可批准的人', '名单内的人（负责人与值班）'), ('三个期限', '提醒、截止、执行')]
    CH, CG = 72, 12
    GH = 40 + len(binds) * CH + (len(binds) - 1) * CG + 18
    f.group(GX, GY, GW, GH, '审批记录绑定的内容', kind='state')
    for i, (t, l) in enumerate(binds):
        f.card(GX + 16, GY + 36 + i * (CH + CG), GW - 32, t, [l], kind='state', h=CH, tsize=18,
               badge=i + 1, align='left', shadow=False)
    # 中：主线状态与两组核对
    MX, MW = 418, 252
    cx = MX + MW / 2
    pend = f.card(MX + 16, 100, MW - 32, '待审批', ['pending'], kind='human', h=70, tsize=19)
    chk1 = f.card(MX, 214, MW, '决定的四项核对', ['名单内且非本人', '在截止时间之前', '卡片签名、证据版本一致', '决定编号去重'],
                  kind='code', h=150, tsize=18, align='left')
    appr = f.card(MX + 16, 408, MW - 32, '已批准', ['approved'], kind='code', h=70, tsize=19)
    chk2 = f.card(MX, 522, MW, '执行前的五项核对', ['在执行期限之内', '证据版本未变', '复核条件仍成立', '动作签名与批准一致',
                                                 '是当前请求，只用一次'],
                  kind='code', h=178, tsize=18, align='left')
    used = f.card(MX + 16, 746, MW - 32, '已消耗', ['操作号 op-1，只此一次'], kind='state', h=70, tsize=19)
    for a, b, lab in ((pend, chk1, '审批人决定'), (chk1, appr, '全部通过'), (appr, chk2, '执行器领取'), (chk2, used, '登记操作号')):
        f.arrow((cx, a['b'] + 4), (cx, b['y'] - 8), style='main', towards=(cx, b['cy']))
        f.pill(cx - 12, (a['b'] + b['y']) / 2 + 6, lab, anchor='end')
        assert cx - 12 - text_width(lab, 17) - 8 > GX + GW + 4, f'“{lab}”标签压到左侧分组'
    # 右：待审批的其他去向，以及执行前核对失败
    RX, RW = 742, 222
    outs = [('已拒绝', '审批人拒绝，交给人工', 'risk'), ('已过期', '截止未决定，交给人工', 'risk'),
            ('已撤回', '任务取消，随之结束', 'state'), ('已被取代', '按新证据重新请求审批', 'state')]
    OH, OG, OY = 68, 8, 86
    bus = 706
    os_ = [f.card(RX, OY + i * (OH + OG), RW, t, [l], kind=k, h=OH, tsize=18, shadow=False, pad=12)
           for i, (t, l, k) in enumerate(outs)]
    # 一条主干分出四支：主干与竖向总线用中性色，各支按去向着色
    f.raw(f'<path d="M{pend["r"] + 4},{pend["cy"]} L{bus},{pend["cy"]}" stroke="#64748b" stroke-width="2"/>')
    f.raw(f'<path d="M{bus},{os_[0]["cy"]} L{bus},{os_[-1]["cy"]}" stroke="#64748b" stroke-width="2"/>')
    f.raw(f'<circle cx="{bus}" cy="{pend["cy"]}" r="4" fill="#64748b"/>')
    assert os_[0]['cy'] < pend['cy'] < os_[-1]['cy'], '主干应落在总线范围内'
    for o, (_, _, k) in zip(os_, outs):
        f.arrow((bus, o['cy']), (RX - 8, o['cy']), style='flow' if k == 'state' else 'fail', towards=(o['cx'], o['cy']))
    assert chk1['r'] + 20 < bus < RX - 20 and OY + 4 * (OH + OG) < 408, '分叉线与右列卡片位置'
    # 已批准、尚未使用时出现新证据或新的请求：同样被取代
    sup = os_[-1]
    f.raw(f'<path d="M{appr["r"] + 4},{appr["cy"]} L{sup["cx"]},{appr["cy"]}" stroke="#64748b" stroke-width="2" fill="none"/>')
    f.arrow((sup['cx'], appr['cy']), (sup['cx'], sup['b'] + 8), style='flow', towards=(sup['cx'], sup['cy']))
    f.pill((appr['r'] + sup['cx']) / 2 + 30, appr['cy'] + 22, '使用前有新证据或新请求')
    assert appr['cy'] - 14 > sup['b'] + 20, '取代回边需要可见的竖段'
    void = f.card(RX, chk2['cy'] - 60, RW, '已作废', ['过期限、条件变化或交接', '任务交给人工', '验收时未用的也作废'], kind='risk', h=120,
                  tsize=18, pad=12)
    f.arrow((chk2['r'] + 4, chk2['cy']), (RX - 8, chk2['cy']), style='fail', towards=(void['cx'], void['cy']))
    f.pill((chk2['r'] + RX) / 2, chk2['cy'] - 18, '不成立', color='#dc2626')
    f.text(GX, 860, '同一决定编号重复投递：返回首次结果，不再写入；第二位审批人看到“已决定”。被系统拒收的决定不占用编号。',
           17, SUB, maxw=930)
    f.legend(GX, 902, ['human', 'code', 'state', 'risk'], extra=[('main', '主线'), ('fail', '终止'), ('flow', '退回或结束')])
    f.save('12-approval-lifecycle.svg')


def reconcile_flow():
    f = Figure(1000, 940, '图 12-3 结果不明时的核对流程',
               '起点是操作已登记、结果未写回。先按操作号查询下游：查到了就写回结果，来源记为查询，然后验收。查不到时看下游契约：'
               '下游支持幂等键、且操作号仍在保留期内，就用同一操作号重发，成功后写回，来源记为重发；仍然超时、没有幂等键或已过保留期，就记一次结果未知，按间隔再查。'
               '达到核对上限之前回到查询；达到上限后交给人工核对，注明操作号和已查次数，不重发。左侧列出三种不能采用的恢复做法：'
               '换新操作号重发、查不到就判失败、重新调用模型再决定。',
               label='图 12-3｜结果不明时的核对流程：先查，再按下游契约决定，最后交给人工')
    CX = 500
    s = f.card(CX - 160, 84, 320, '操作已登记、结果未写回', ['任务停在等待工具'], kind='state', h=72, tsize=19)
    q = f.card(CX - 120, 194, 240, '按操作号查询下游', [], kind='external', h=56, tsize=19)
    d1 = diamond(f, CX, 322, 220, 84, '查到了吗？')
    d2 = diamond(f, CX, 452, 260, 84, '幂等键仍有效吗？')
    u = f.card(CX - 130, 538, 260, '记一次结果未知', ['按间隔安排下一次查询'], kind='state', h=78, tsize=19)
    d3 = diamond(f, CX, 690, 270, 84, '达到核对上限吗？')
    h = f.card(CX - 170, 776, 340, '交给人工核对', ['注明操作号与已查次数，不重发'], kind='human', h=78, tsize=19)
    RX, RW = 704, 262
    wb = f.card(RX, d1['cy'] - 50, RW, '写回结果并验收', ['来源：查询或重发'], kind='code', h=100, tsize=19)
    rs = f.card(RX, d2['cy'] - 38, RW, '用同一操作号重发', ['支持幂等键且在保留期内'], kind='external', h=76, tsize=19)
    # 主干
    f.arrow((CX, s['b'] + 4), (CX, q['y'] - 8), style='main', towards=(CX, q['cy']))
    f.arrow((CX, q['b'] + 4), (CX, d1['t'] - 6), style='main', towards=(CX, d1['cy']))
    f.arrow((CX, d1['b'] + 4), (CX, d2['t'] - 6), style='main', towards=(CX, d2['cy']))
    f.pill(CX + 14, (d1['b'] + d2['t']) / 2 + 6, '否', anchor='start')
    f.arrow((CX, d2['b'] + 4), (CX, u['y'] - 8), style='main', towards=(CX, u['cy']))
    f.pill(CX + 14, (d2['b'] + u['y']) / 2 + 6, '否', anchor='start')
    f.arrow((CX, u['b'] + 4), (CX, d3['t'] - 6), style='main', towards=(CX, d3['cy']))
    f.arrow((CX, d3['b'] + 4), (CX, h['y'] - 8), style='fail', towards=(CX, h['cy']))
    f.pill(CX + 14, (d3['b'] + h['y']) / 2 + 6, '是', color='#dc2626', anchor='start')
    # 是：写回或重发
    f.arrow((d1['r'] + 4, d1['cy']), (RX - 8, d1['cy']), style='ok', towards=(wb['cx'], wb['cy']))
    f.pill((d1['r'] + RX) / 2, d1['cy'] - 16, '是', color='#0f766e')
    f.arrow((d2['r'] + 4, d2['cy']), (RX - 8, d2['cy']), style='main', towards=(rs['cx'], rs['cy']))
    f.pill((d2['r'] + RX) / 2, d2['cy'] - 16, '是')
    rx = rs['cx']
    f.arrow((rx, rs['y'] - 4), (rx, wb['b'] + 8), style='ok', towards=(rx, wb['cy']))
    f.pill(rx + 12, (rs['y'] + wb['b']) / 2 + 6, '成功', color='#0f766e', anchor='start')
    yl = u['cy']
    f.arrow((rx, rs['b'] + 4), (rx, yl), (u['r'] + 8, yl), style='loop', rounded=8, towards=(u['cx'], u['cy']))
    f.pill((u['r'] + rx) / 2 + 20, yl - 16, '仍然超时')
    # 否：到点再查
    lx = 316
    f.arrow((d3['l'] - 4, d3['cy']), (lx, d3['cy']), (lx, q['cy']), (q['x'] - 8, q['cy']), style='loop', rounded=10,
            towards=(q['cx'], q['cy']))
    ly = 330
    f.pill(lx - 12, ly, '否：到点再查', anchor='end')
    assert q['b'] < ly - 20 and ly + 12 < 400, '回路标签应在查询与左侧卡片之间'
    # 不能采用的做法
    bad = f.card(36, 400, 250, '不能这样恢复', ['换新操作号重发', '查不到就判失败', '重新调用模型再决定'],
                 kind='risk', h=140, tsize=19, align='left', dashed=True)
    assert bad['r'] + 20 < lx, '左侧卡片应避开回路'
    assert h['b'] + 30 < 904 - 13, '图例应与底部卡片留出间距'
    f.legend(36, 904, ['state', 'external', 'code', 'human', 'risk'], extra=[('main', '流程'), ('loop', '再查')])
    f.save('12-reconcile-flow.svg')


if __name__ == '__main__':
    recovery_boundary()
    approval_lifecycle()
    reconcile_flow()
