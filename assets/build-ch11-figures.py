"""第 11 章插图：图 11-1 任务记录是唯一事实来源；图 11-2 任务状态转换；图 11-3 租约过期与令牌栅栏。"""
from figlib import Figure, SUB, MUTED, chip, text_width


def source_of_truth():
    f = Figure(1000, 1010, '图 11-1 任务记录是唯一的事实来源',
               '上排是三类写入方：模型只返回提议，经系统校验后由持有租约的执行器转成所有者事件，带令牌写入；'
               '值班人员与外部系统发出取消、补充、批准等外部事件，不带令牌。所有写入都经过唯一写入口：核对读取时的版本，'
               '所有者事件核对当前租约令牌，检查写入规则（身份与控制字段不可改、审批动作与事实来源按事件限定、取消协议、在途调用），查转换表，通过后版本加一，并在同一次提交中写一条执行记录。'
               '中间是任务记录的四组字段：身份（编号、租户、业务键、目标）、内容（事实、观察、结果）、进行中（待执行调用、待批与已批准的动作、取消标记）、控制（状态、版本、租约、预算）。下排是从任务记录读出的投影：'
               '模型上下文、值班界面与审批卡片、审计与回放；投影只读，不能回写任务记录。',
               label='图 11-1｜任务记录是唯一的事实来源：谁能写、经过哪里、谁来读')
    TOP = 92
    m = f.card(36, TOP, 240, '模型提议', ['工具、完成或求助', '没有状态与版本字段'], kind='model', h=100, tsize=18)
    ex = f.card(380, TOP, 250, '执行器（持有租约）', ['把校验后的提议', '转成所有者事件'], kind='code', h=100, tsize=18)
    hu = f.card(716, TOP, 250, '值班人员与外部系统', ['取消、补充、批准', '外部事件，不带令牌'], kind='human', h=100, tsize=18)
    f.arrow((m['r'] + 4, m['cy']), (ex['x'] - 8, ex['cy']), style='model')
    f.pill((m['r'] + ex['x']) / 2, m['cy'] - 14, '系统校验', color='#b45309')
    gate = f.card(150, 262, 700, '唯一写入口 Update', [
        '1 版本等于读取时的版本，否则冲突，重读后重新判断',
        '2 所有者事件：令牌必须是当前租约的令牌',
        '3 写入规则：受保护字段、审批与事实来源、取消协议、在途调用',
        '4 转换表允许这次状态变化',
        '5 版本加一，执行记录在同一次提交中写入'], kind='code', h=198, tsize=19, align='left')
    assert gate['x'] < ex['cx'] < gate['r'] and gate['x'] < hu['cx'] < gate['r'], '两支写入箭头应落在写入口上'
    f.arrow((ex['cx'], ex['b'] + 4), (ex['cx'], gate['y'] - 8), style='main')
    f.pill(ex['cx'] + 12, (ex['b'] + gate['y']) / 2 + 6, '所有者事件 + 令牌', anchor='start')
    f.arrow((hu['cx'], hu['b'] + 4), (hu['cx'], gate['y'] - 8), style='main')
    f.pill(hu['cx'] - 12, (hu['b'] + gate['y']) / 2 + 6, '外部事件', anchor='end')
    GY = 520
    f.group(40, GY, 920, 216, '任务记录（事实来源）', kind='state')
    cols = [('身份', ['TaskID、TenantID', '业务键 Key', '目标 Goal']),
            ('内容', ['Facts（事实）', 'Evidence（观察）', 'Outcome（结果）']),
            ('进行中', ['PendingAction', 'PendingApproval', 'ApprovedAction', '取消标记']),
            ('控制', ['Status、Version', 'Lease：持有者', '与令牌', '工具预算'])]
    GH = 216
    cs = [f.card(62 + i * 222, GY + 30, 206, t, l, kind='state', h=164, tsize=18) for i, (t, l) in enumerate(cols)]
    assert all(c['b'] + 12 < GY + GH for c in cs), '字段卡片应留在任务记录分组内'
    assert cs[-1]['r'] < 940
    f.arrow((gate['cx'], gate['b'] + 4), (gate['cx'], GY - 8), style='main')
    f.pill(gate['cx'] + 12, (gate['b'] + GY) / 2 + 6, '提交', anchor='start')
    PY = 808
    outs = [('模型上下文', ['按第 8 章信封投影'], 'model'),
            ('值班界面与审批卡片', ['状态、待批动作、证据'], 'human'),
            ('审计与回放', ['读执行记录：谁、何时、', '凭哪个令牌改了什么'], 'state')]
    ps = [f.card(40 + i * 320, PY, 280, t, l, kind=k, h=96, tsize=18) for i, (t, l, k) in enumerate(outs)]
    for p in ps:
        f.arrow((p['cx'], GY + GH + 4), (p['cx'], PY - 8), style='loop')
    f.pill((ps[0]['cx'] + ps[1]['cx']) / 2, (GY + GH + PY) / 2 + 6, '只读投影，不回写')
    assert ps[0]['b'] + 30 < 950 - 13, '图例应与下排卡片留出间距'
    assert gate['b'] + 40 < GY, '写入口与任务记录之间要留出“提交”标签'
    f.legend(36, 950, ['model', 'code', 'human', 'state'])
    f.legend(36, 980, [], extra=[('main', '写入'), ('model', '模型提议'), ('loop', '读取')], neutral=False)
    f.save('11-source-of-truth.svg')


def state_machine():
    f = Figure(1000, 900, '图 11-2 任务状态与转换',
               '状态按租约分三层。上层无人持有租约：排队、等待人工回答、等待审批。中层由执行器持有租约：运行中、等待工具。'
               '下层是终态：完成、交给人工、失败、已取消，进入后不再转换。执行器领取排队任务进入运行中；登记并发出工具调用进入等待工具，'
               '结果写回后回到运行中；持有者的租约过期后，另一个执行器可以接手，状态不变、令牌加一；需要审批或回答时转入上层并释放租约，批准或回答后回到排队。验收通过才完成；'
               '无进展、预算用尽或结果不明时交给人工；不可恢复的错误转为失败。排队或等人时收到取消立即结束；'
               '运行中或等待工具时收到取消只置标记，执行器在下一个安全点确认取消。失败与确认取消要求在途调用都已写回，只从运行中发出；'
               '交给人工可以从两种持有状态发出。',
               label='图 11-2｜任务状态与转换：模型的提议不在箭头上，箭头都是运行时事件')
    # 上层：无人持有租约
    B1, B2, B3 = 84, 344, 620
    f.group(24, B1, 952, 182, '无人持有租约：排队或等人', kind='state')
    q = f.card(150, B1 + 64, 180, '排队', ['queued'], kind='state', h=80, tsize=18)
    ni = f.card(420, B1 + 64, 190, '等待回答', ['needs_input'], kind='human', h=80, tsize=18)
    aa = f.card(700, B1 + 64, 230, '等待审批', ['awaiting_approval'], kind='human', h=80, tsize=18)
    # 中层：执行器持有租约
    f.group(24, B2, 952, 200, '执行器持有租约', kind='code')
    ru = f.card(60, B2 + 46, 370, '运行中', ['running'], kind='code', h=80, tsize=18)
    wt = f.card(620, B2 + 46, 240, '等待工具', ['waiting_tool'], kind='external', h=80, tsize=18)
    note = '这一层收到取消只置标记，执行器在安全点确认。'
    nx = 450
    f.text(nx, B2 + 30, note, 17, SUB, maxw=480)
    # 下层：终态
    f.group(24, B3, 952, 150, '终态', kind='risk')
    tw, tx = 210, [40, 280, 520, 760]
    co = f.card(tx[0], B3 + 44, tw, '完成', ['completed'], kind='state', h=80, tsize=18)
    ho = f.card(tx[1], B3 + 44, tw, '交给人工', ['handed_off'], kind='human', h=80, tsize=18)
    fa = f.card(tx[2], B3 + 44, tw, '失败', ['failed'], kind='risk', h=80, tsize=18)
    ca = f.card(tx[3], B3 + 44, tw, '已取消', ['cancelled'], kind='state', h=80, tsize=18)
    # 领取
    assert ru['x'] < q['cx'] < ru['r']
    f.arrow((q['cx'], q['b'] + 4), (q['cx'], ru['y'] - 8), style='main')
    f.pill(q['cx'] + 10, (q['b'] + ru['y']) / 2 + 14, '领取', anchor='start')
    # 工具调用往返
    y1, y2 = ru['cy'] - 14, ru['cy'] + 14
    f.arrow((ru['r'] + 4, y1), (wt['x'] - 8, y1), style='main')
    f.pill((ru['r'] + wt['x']) / 2, y1 - 14, '登记并发出')
    f.arrow((wt['x'] - 4, y2), (ru['r'] + 8, y2), style='main')
    f.pill((ru['r'] + wt['x']) / 2, y2 + 26, '结果写回')
    # 接手：租约过期后另一个执行器领取，状态不变、令牌加一（两种持有状态都适用，以等待工具为例）
    xl, xr2, yr = wt['x'] + 40, wt['r'] - 40, B2 + 154
    f.arrow((xl, wt['b'] + 4), (xl, yr), (xr2, yr), (xr2, wt['b'] + 8), style='main', rounded=8,
            towards=(xr2, wt['cy']))
    f.pill((xl + xr2) / 2, yr, '接手：令牌 +1')
    hn = '等待工具时同样可以交接给人工'
    f.text(wt['cx'], B2 + 190, hn, 17, SUB, '400', 'middle')
    assert yr + 13 + 4 < B2 + 190 - 17, '交接说明应在接手自环下方'
    assert wt['cx'] + text_width(hn, 17) / 2 < 940, '交接说明应避开右侧取消线'
    # 请求审批、请求回答：从运行中顶边出发，走两层之间的通道
    ya, yn = B2 - 22, B2 - 52
    xa, xn = ru['r'] - 30, ru['r'] - 80
    xaa = aa['cx'] - 40
    f.arrow((xa, ru['y'] - 4), (xa, ya), (xaa, ya), (xaa, aa['b'] + 8), style='main', rounded=8,
            towards=(aa['cx'], aa['cy']))
    f.pill((ni['r'] + aa['x']) / 2 + 20, ya, '请求审批')
    f.arrow((xn, ru['y'] - 4), (xn, yn), (ni['cx'], yn), (ni['cx'], ni['b'] + 8), style='main', rounded=8,
            towards=(ni['cx'], ni['cy']))
    f.pill((xn + ni['cx']) / 2 + 8, yn, '请求回答')
    assert B1 + 182 < yn - 13 and yn + 13 < ya - 13 and ya + 13 < B2, '两层之间的通道太窄'
    assert q['cx'] + 60 < xn < xa < ru['r'], '两条竖线应从运行中顶边出发，并避开领取箭头'
    # 回答、批准：回到排队
    f.arrow((ni['x'] - 4, ni['cy']), (q['r'] + 8, q['cy']), style='flow')
    f.pill((q['r'] + ni['x']) / 2, ni['cy'] - 14, '回答')
    yt = B1 + 36
    f.arrow((aa['cx'] + 40, aa['y'] - 4), (aa['cx'] + 40, yt), (q['cx'], yt), (q['cx'], q['y'] - 8), style='flow',
            rounded=8, towards=(q['cx'], q['cy']))
    f.pill((ni['cx'] + aa['cx']) / 2, yt, '批准')
    # 进入终态
    gb = B2 + 200
    assert ru['x'] < co['cx'] < ru['r'], '“验收通过”应从运行中正下方出发'
    f.arrow((co['cx'], ru['b'] + 4), (co['cx'], co['y'] - 8), style='ok')
    yl = (gb + B3) / 2 + 6
    f.pill(co['cx'] + 10, yl, '验收通过', color='#0f766e', anchor='start')
    # 交接：运行中或等待工具都可以（结果不明时也交给人工），从持有层整体引出
    xh = ho['cx'] - 60
    f.arrow((xh, gb + 4), (xh, ho['y'] - 8), style='flow')
    f.pill(xh + 10, yl, '交接', anchor='start')
    # 失败、确认取消：要求在途调用都已写回，所以只从运行中出发
    xc, xf = ru['r'] - 20, ru['r'] - 60
    yc, yf = gb + 14, gb + 34
    xcd, xfd = ca['cx'] - 40, fa['cx']
    f.arrow((xc, ru['b'] + 4), (xc, yc), (xcd, yc), (xcd, ca['y'] - 8), style='fail', rounded=8,
            towards=(xcd, ca['cy']))
    f.arrow((xf, ru['b'] + 4), (xf, yf), (xfd, yf), (xfd, fa['y'] - 8), style='fail', rounded=8,
            towards=(xfd, fa['cy']))
    f.pill(xcd + 10, yl + 6, '确认取消', color='#dc2626', anchor='start')
    f.pill(xfd + 10, yl + 12, '失败', color='#dc2626', anchor='start')
    assert xh < xf < xc < ru['r'] and co['cx'] < xh, '四支向下的线从左到右依次排开，互不交叉'
    assert yc + 12 < yf and yf + 26 < B3, '两条横线之间与终态层之间要留出间距'
    assert nx > xa + 20 and nx + text_width(note, 17) < 960, '说明文字应避开请求审批的竖线'
    # 排队或等人时取消：沿右侧直接结束
    xr = 948
    f.arrow((xr, B1 + 182 + 4), (xr, ca['y'] - 8), style='fail', towards=(ca['cx'] + 80, ca['cy']))
    f.pill(xr - 10, B1 + 182 + 26, '取消：立即结束', color='#dc2626', anchor='end')
    assert ca['x'] < xr < ca['r'] and wt['r'] + 40 < xr, '右侧取消线应避开等待工具卡片'
    assert xaa + 12 < xr - 10 - text_width('取消：立即结束', 17) - 8, '“取消”标签不应压住请求审批的竖线'
    f.legend(36, 812, ['state', 'human', 'code', 'external', 'risk'])
    f.legend(36, 842, [], extra=[('main', '执行器事件'), ('flow', '人或交接'), ('ok', '完成'), ('fail', '失败或取消')],
             neutral=False)
    f.save('11-state-machine.svg')


def lease_fencing():
    f = Figure(1000, 900, '图 11-3 租约过期与令牌栅栏',
               '四条竖线自左向右是 w1 执行器、任务存储、w2 执行器、事故记录，时间自上而下。10:02:00 w1 领取任务，得到令牌 1，'
               '租约到 10:02:30。w1 随后停顿，租约按存储的时钟到期。10:02:32 w2 接手，得到令牌 2，写入观察，'
               '并带令牌 2 写事故摘要，均被接受。10:02:40 w1 醒来，带令牌 1 写观察，被任务存储拒绝；'
               '带令牌 1 写事故摘要，事故记录已经见过令牌 2，也拒绝。若事故记录不检查令牌，w1 的旧摘要会覆盖 w2 的新摘要。',
               label='图 11-3｜租约过期与令牌栅栏：旧持有者醒来后，靠写入方核对令牌挡住它')
    cols = [('w1 执行器', 'code'), ('任务存储', 'state'), ('w2 执行器', 'code'), ('事故记录（下游）', 'external')]
    X = [230, 460, 690, 880]
    W = [170, 170, 170, 190]
    TOP, BOT = 90, 760
    heads = [chip(f, X[i] - W[i] / 2, TOP, t, kind=k, w=W[i], h=48) for i, (t, k) in enumerate(cols)]
    for x in X:
        f.raw(f'<path d="M{x},{TOP + 52} L{x},{BOT}" stroke="{MUTED}" stroke-width="1.5" stroke-dasharray="4 5"/>')
    f.text(36, TOP + 30, '时间', 17, SUB, '600')

    def at(y, s):
        f.text(36, y + 6, s, 17, SUB)

    def msg(y, a, b, label, style='main', color=None, pad=6):
        x0, x1 = X[a], X[b]
        d = 1 if x1 > x0 else -1
        f.arrow((x0 + d * pad, y), (x1 - d * 8, y), style=style)
        f.pill((x0 + x1) / 2, y - 14, label, color=color or (SUB if style == 'main' else '#dc2626'))

    y = 180
    at(y, '10:02:00')
    msg(y, 0, 1, '领取：令牌 1')
    f.pill(X[1] + 14, y + 30, '租约到 10:02:30', anchor='start')
    pause = f.card(X[0] - 70, 236, 140, '停顿', ['GC、网络', '或虚拟机迁移'], kind='risk', h=290, tsize=18)
    y = 300
    at(y, '10:02:30')
    f.pill(X[1], y + 6, '租约到期（存储的时钟）', color='#b91c1c', bg='#fef2f2', border='#f87171')
    y = 370
    at(y, '10:02:32')
    msg(y, 2, 1, '接手：令牌 2')
    y = 430
    at(y, '10:02:34')
    msg(y, 2, 1, '写观察（令牌 2）', style='ok', color='#0f766e')
    y = 490
    at(y, '10:02:35')
    msg(y, 2, 3, '写摘要（令牌 2）', style='ok', color='#0f766e')
    assert pause['b'] + 20 < 570, '停顿块应在 w1 醒来之前结束'
    y = 580
    at(y, '10:02:40')
    msg(y, 0, 1, '写观察（令牌 1）')
    msg(y + 44, 1, 0, '拒绝：令牌已过时', style='fail')
    y = 680
    at(y, '10:02:41')
    msg(y, 0, 3, '写摘要（令牌 1）')
    msg(y + 44, 3, 0, '拒绝：已接受过令牌 2', style='fail')
    f.text(36, 800, '令牌由存储在每次领取时加一。只有写入方核对令牌，旧持有者才会被挡住；', 17, SUB, maxw=930)
    f.text(36, 826, '不检查令牌的事故记录会接受 w1 的写入，旧摘要覆盖新摘要（示例 stale_owner_fenced）。', 17, SUB, maxw=930)
    f.legend(36, 866, ['code', 'state', 'external', 'risk'], extra=[('main', '请求'), ('ok', '被接受'), ('fail', '被拒绝')])
    f.save('11-lease-fencing.svg')


if __name__ == '__main__':
    source_of_truth()
    state_machine()
    lease_fencing()
