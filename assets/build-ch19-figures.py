"""第 19 章插图：图 19-1 流程状态与等待对象；图 19-2 自然语言事件进入流程；图 19-3 撤回按阶段处理。"""
from figlib import Figure, chip


def states():
    f = Figure(1000, 1244, '图 19-1 保修换货流程的状态与等待对象',
               '左列自上而下是流程状态：等待补材料、故障判定、商务审批、待发货、发货中、等待旧件寄回、已关闭。'
               '右侧写出每个状态在等谁、期限是多少：等待补材料等客户，第 3 天提醒，第 7 天到期关闭；故障判定等技术支持，4 小时提醒，24 小时升级给组长；'
               '商务审批只在高值或过保时经过，不需要时从故障判定直接进入待发货；商务审批等售后经理（第二阶段再加财务），24 小时提醒，48 小时升级；待发货等系统，撤回或改地址待确认时暂停，未确认的请求合计最长暂停 48 小时；发货中等仓储系统，结果不明先对账；'
               '等待旧件寄回等客户，第 20 天提醒，第 30 天转售后专员。补材料会让判定与批准失效，流程回到故障判定。'
               '底部把三种“没有成功”分开记录：业务结论写在流程结论里，执行问题写在操作记录里，等待人工写成带期限的人工任务。',
               label='图 19-1｜每个未关闭的状态都写明在等谁、等到什么时候')
    LX, LW, RX, RW = 110, 304, 452, 512
    rows = [
        ('等待补材料', 'awaiting_materials', '等客户', ['第 3 天提醒；第 7 天到期，关闭为 expired'], 'external'),
        ('故障判定', 'triage', '等技术支持', ['4 小时提醒；24 小时升级给技术支持组长'], 'human'),
        ('商务审批', 'awaiting_approval', '等售后经理（第二阶段加财务）', ['24 小时提醒；48 小时升级；一方拒绝即关闭'], 'human'),
        ('待发货', 'ready_to_ship', '等系统发货', ['撤回或改地址待确认时暂停，合计最长 48 小时'], 'code'),
        ('发货中', 'shipping', '等仓储系统', ['结果不明时按操作号对账，不重发'], 'external'),
        ('等待旧件寄回', 'awaiting_return', '等客户', ['第 20 天提醒；第 30 天转售后专员'], 'external'),
    ]
    S = []
    y = 84
    for i, (t, code, who, lines, kind) in enumerate(rows):
        s = f.card(LX, y, LW, t, [code], kind='state', h=84, badge=i + 1, align='left')
        o = f.card(RX, y, RW, who, lines, kind=kind, h=84, align='left', shadow=False)
        f.arrow((s['r'] + 4, s['cy']), (o['x'] - 6, o['cy']), style='flow', towards=(o['cx'], o['cy']))
        S.append(s)
        y = s['b'] + 34
    close = f.card(LX, y, LW, '已关闭', ['closed＋结论'], kind='state', h=84, badge=7, align='left', strong=True)
    f.card(RX, y, RW, '结论写在 outcome 字段', ['replaced、no_fault、rejected、withdrawn、expired'], kind='state', h=84,
           align='left', shadow=False, dashed=True)
    S.append(close)
    for a, b in zip(S, S[1:]):
        f.arrow((a['cx'], a['b'] + 4), (b['cx'], b['y'] - 6), style='main', towards=(b['cx'], b['cy']))
    # 补材料使判定与批准失效：从商务审批、待发货回到故障判定
    s2, s3, s4 = S[1], S[2], S[3]
    f.arrow((s4['x'] - 4, s4['cy']), (50, s4['cy']), (50, s2['cy']), (s2['x'] - 6, s2['cy']), style='loop',
            towards=(s2['cx'], s2['cy']))
    # 商务审批的回路并入同一条虚线（汇入点不画箭头）
    f.raw(f'<path d="M{s3["x"] - 4},{s3["cy"]} L50,{s3["cy"]}" stroke="#64748b" stroke-width="2" fill="none" '
          f'stroke-dasharray="7 5" stroke-linecap="round"/>')
    f.raw(f'<circle cx="50" cy="{s3["cy"]}" r="4" fill="#64748b"/>')
    # 不需要审批时跳过商务审批：左侧细线，与回路的汇入线相交处留白
    BX = 80
    f.raw(f'<rect x="{BX - 6}" y="{s3["cy"] - 5}" width="12" height="10" fill="#ffffff"/>')
    f.arrow((s2['x'] - 4, s2['b'] - 18), (BX, s2['b'] - 18), (BX, s4['y'] + 18), (s4['x'] - 6, s4['y'] + 18),
            style='flow', towards=(s4['cx'], s4['y'] + 18))
    gy = close['b'] + 60
    f.group(36, gy, 928, 196, '三种“没有成功”，分开记录', kind='state')
    cols = [
        (60, '业务结论', ['无故障、审批拒绝、撤回、到期', '写进 outcome，流程正常关闭'], 'state'),
        (360, '执行问题', ['建单超时、取消失败', '写进操作记录，先对账再决定'], 'risk'),
        (660, '等待人工', ['分拣、判定、审批、逾期', '写成任务：岗位、认领人、期限'], 'human'),
    ]
    for x, t, lines, kind in cols:
        f.card(x, gy + 34, 280, t, lines, kind=kind, h=130, align='left')
    f.legend(36, gy + 240, ['state', 'external', 'human', 'code', 'risk'])
    f.legend(36, gy + 270, [], extra=[('main', '主路径'), ('flow', '等待对象；左侧为无需审批时跳过'), ('loop', '材料变化后重新判定')], neutral=False)
    f.save('19-case-states.svg')
    return gy + 294


def intake():
    f = Figure(1000, 1152, '图 19-2 自然语言事件怎样进入流程',
               '客户邮件先按 Message-ID 去重，缺少时按发件人与正文生成键；模型只提出事件：类型、原文引用与字段，不提出状态、批准或动作；'
               '系统校验依次检查发件人、事件类型、原文引用、当前状态与字段。通过后分两路：补材料（不含收货地址）、询问进度、旧件运单直接生效；'
               '撤回改变流程方向，改收货地址改变发货去向，二者先发确认编号，申请人在门户确认后才生效，确认期间暂停发货；未确认的请求合计最长暂停 48 小时，重复请求不续期。校验不通过的邮件交给人工分拣，原因代码写进任务。'
               '所有改变都经过唯一写入口：按转换表推进状态，记录版本与计时器。员工的判定与审批走结构化卡片，卡片引用材料版本与动作摘要，决定编号去重；'
               '仓储系统的回调按事件编号去重。后两条入口不经过模型。',
               label='图 19-2｜模型把邮件翻译成事件提议，系统决定它能不能改变流程')
    LX, LW, RX, RW = 36, 500, 584, 380
    mail = f.card(LX, 76, LW, '客户邮件', ['“设备重新上电后恢复了，这次换货先不用了，撤回申请。”'], kind='external', h=84,
                  align='left')
    steps = [
        ('去重', ['按 Message-ID；缺少时按发件人与正文生成键'], 'code'),
        ('模型提议事件', ['类型、原文引用、字段；不提出状态与批准'], 'model'),
        ('系统校验', ['发件人 → 类型 → 引用 → 当前状态 → 字段', '顺序固定，第一个不通过的原因写进任务'], 'code'),
    ]
    S = [mail]
    y = mail['b'] + 40
    for i, (t, lines, kind) in enumerate(steps):
        c = f.card(LX, y, LW, t, lines, kind=kind, h=84 if len(lines) == 1 else 104, badge=i + 1, align='left')
        S.append(c)
        y = c['b'] + 40
    for a, b in zip(S, S[1:]):
        f.arrow((a['cx'], a['b'] + 4), (b['cx'], b['y'] - 6), style='main', towards=(b['cx'], b['cy']))
    note = f.card(RX, S[2]['y'] - 44, RW, '提议的结构', ['kind：materials、question、', 'return_shipped、withdraw',
                                                    'quote：邮件原文中的片段', 'fields：序列号、日志、运单号等'],
                  kind='model', h=144, align='left', dashed=True, shadow=False)
    f.arrow((S[2]['r'] + 4, S[2]['cy']), (note['x'] - 6, S[2]['cy']), style='model', towards=(note['cx'], note['cy']))
    chk = S[3]
    human = f.card(RX, chk['y'] + 6, RW, '人工分拣', ['不通过：bad_kind、unknown_sender 等', '2 小时提醒，4 小时升级'],
                   kind='human', h=96, align='left')
    f.arrow((chk['r'] + 4, human['cy']), (human['x'] - 6, human['cy']), style='fail', towards=(human['cx'], human['cy']))
    oy = chk['b'] + 60
    direct = f.card(LX, oy, 440, '直接生效', ['补材料（不含地址）：版本加一', '询问进度：只回复，状态不变', '旧件运单：记录，以仓库签收为准'],
                    kind='code', h=128, align='left')
    confirm = f.card(524, oy, 440, '先确认，再生效', ['撤回、改收货地址：发确认编号', '申请人在门户确认，期满恢复处理', '暂停合计最长 48 小时，不续期'], kind='external', h=128, align='left')
    f.arrow((LX + 120, chk['b'] + 4), (LX + 120, oy - 6), style='main', towards=(LX + 120, direct['cy']))
    f.arrow((LX + 380, chk['b'] + 4), (LX + 380, oy - 30), (confirm['x'] + 120, oy - 30), (confirm['x'] + 120, oy - 6),
            style='flow', towards=(confirm['x'] + 120, confirm['cy']))
    f.pill(LX + 400, chk['b'] + 30, '改变方向或去向的事件', anchor='start')
    wy = direct['b'] + 56
    write = f.card(36, wy, 928, '唯一写入口', ['按转换表推进状态；同一次提交写入版本、人工任务与计时器'], kind='state', h=84,
                   strong=True)
    f.arrow((direct['cx'], direct['b'] + 4), (direct['cx'], wy - 6), style='main', towards=(direct['cx'], write['cy']))
    f.arrow((confirm['cx'], confirm['b'] + 4), (confirm['cx'], wy - 6), style='flow', towards=(confirm['cx'], write['cy']))
    f.pill(confirm['cx'] + 12, (confirm['b'] + wy) / 2 + 6, '确认后', anchor='start')
    by = write['b'] + 56
    staff = f.card(36, by, 440, '员工决定（结构化卡片）', ['卡片引用材料版本与动作摘要', '决定编号去重；不经过模型'], kind='human',
                   h=104, align='left')
    cb = f.card(524, by, 440, '仓储回调', ['按事件编号去重', '迟到的回调不重复推进'], kind='external', h=104, align='left')
    for c in (staff, cb):
        f.arrow((c['cx'], c['y'] - 4), (c['cx'], write['b'] + 6), style='flow', towards=(c['cx'], write['cy']))
    f.legend(36, cb['b'] + 44, ['external', 'model', 'code', 'human', 'state'])
    f.legend(36, cb['b'] + 74, [], extra=[('main', '主路径'), ('flow', '其他入口与确认'), ('fail', '交给人工'),
                                          ('model', '模型输出')], neutral=False)
    f.save('19-event-intake.svg')
    return cb['b'] + 98


def withdraw():
    f = Figure(1000, 982, '图 19-3 撤回按所处阶段处理',
               '上排是撤回请求：撤回邮件通过系统校验（必须是申请人、流程处于允许撤回的阶段）后，系统发出确认编号并暂停发货；'
               '申请人确认后撤回生效，确认期（最长 48 小时）满而未确认则恢复处理。下面四列是确认时流程所处的阶段：'
               '发货前，直接关闭为撤回，待审批与计时器作废；发货结果不明，先按操作号对账，未建单则关闭，已建单则转入下一列，已出库则直接转入最后一列；'
               '已建单未出库，在出库前取消发货单，成功则关闭，取消失败说明已经出库，转入最后一列；'
               '已出库，撤回改为退回新件，记录补偿（往返运费不退），生成售后专员任务，新件签收后关闭。'
               '底部说明撤回与发货经过同一个写入口：发货先登记操作再调用仓储系统，撤回按操作的当前状态选择处理方式。',
               label='图 19-3｜撤回不是一个按钮：确认之后，按所处阶段选择处理方式')
    y0 = 92
    chain = [('撤回邮件', 'external', 150), ('系统校验', 'code', 150), ('发确认，暂停发货', 'code', 214),
             ('申请人确认', 'external', 170)]
    C = []
    x = 36
    for t, kind, w in chain:
        C.append(chip(f, x, y0, t, kind, w=w, h=48))
        x += w + 44
    for a, b in zip(C, C[1:]):
        f.arrow((a['r'] + 4, a['cy']), (b['x'] - 6, b['cy']), style='main', towards=(b['cx'], b['cy']))
    lapse = chip(f, C[2]['x'], y0 + 86, '确认期满未确认：恢复处理', 'state', w=260, h=44, dashed=True)
    f.arrow((C[2]['cx'] - 60, C[2]['b'] + 4), (C[2]['cx'] - 60, lapse['y'] - 6), style='loop',
            towards=(C[2]['cx'] - 60, lapse['cy']))
    f.text(36, y0 + 114, '必须是申请人本人；', 17, '#475569')
    f.text(36, y0 + 140, '确认编号只能用一次', 17, '#475569')
    gy = y0 + 196
    GH = 448
    f.group(36, gy, 928, GH, '确认时所处的阶段', kind='state')
    W, G = 196, 32
    xs = [60 + i * (W + G) for i in range(4)]
    heads = [('A 发货前', ['补材料至待发货'], 'state'),
             ('B 结果不明', ['已登记，未知结果'], 'state'),
             ('C 已建单', ['仓库尚未出库'], 'state'),
             ('D 已出库', ['新件在路上或已签收'], 'state')]
    H = [f.card(x, gy + 34, W, t, l, kind=k, h=84, tsize=18, strong=True) for x, (t, l, k) in zip(xs, heads)]
    acts = [('关闭为撤回', ['待审批作废', '计时器作废'], 'code'),
            ('先对账', ['未建单：关闭', '已建单：转 C', '已出库：转 D'], 'code'),
            ('出库前取消', ['成功：关闭', '失败：转 D'], 'external'),
            ('退回新件', ['补偿：运费不退', '售后专员跟进'], 'risk')]
    A = [f.card(x, H[0]['b'] + 44, W, t, l, kind=k, h=128, tsize=18) for x, (t, l, k) in zip(xs, acts)]
    for h, a in zip(H, A):
        f.arrow((h['cx'], h['b'] + 4), (a['cx'], a['y'] - 6), style='main', towards=(a['cx'], a['cy']))
    for a, b, lab in [(A[1], A[2], '已建单'), (A[2], A[3], '已出库')]:
        f.arrow((a['r'] + 4, a['cy']), (b['x'] - 6, b['cy']), style='fail', towards=(b['cx'], b['cy']))
    res = [('结果：无损', ['没有发出任何东西'], 'state'),
           ('结果：等待对账', ['不重发、不猜测'], 'state'),
           ('结果：取消记录', ['状态 cancelled'], 'state'),
           ('结果：有代价', ['新件签收后关闭'], 'risk')]
    for x, a, (t, l, k) in zip(xs, A, res):
        r = f.card(x, a['b'] + 44, W, t, l, kind=k, h=84, tsize=18, shadow=False, dashed=(k == 'risk'))
        f.arrow((a['cx'], a['b'] + 4), (r['cx'], r['y'] - 6), style='flow', towards=(r['cx'], r['cy']))
    f.arrow((C[3]['cx'], C[3]['b'] + 4), (C[3]['cx'], gy - 22), style='main', towards=(C[3]['cx'], gy + 100))
    by = gy + GH + 30
    f.card(36, by, 928, '撤回与发货经过同一个写入口', ['发货先登记操作（结果不明）再调用仓储系统；撤回确认时按操作的当前状态选择 A—D',
                                                  '补偿是一个新的动作，可能失败，代价要记进流程记录'], kind='state', h=104)
    f.legend(36, by + 148, ['external', 'code', 'state', 'risk'])
    f.legend(36, by + 178, [], extra=[('main', '主路径'), ('fail', '处理不成，转下一列'), ('loop', '过期恢复')],
             neutral=False)
    f.save('19-withdraw-stages.svg')
    return by + 202


if __name__ == '__main__':
    for fn in (states, intake, withdraw):
        need = fn()
        print('  content bottom', round(need))
