"""第 16 章插图：图 16-1 受控问数链路；图 16-2 从“是什么”到“为什么”：证据分级；图 16-3 一条问数样例的分层判定。"""
from figlib import Figure


def pipeline():
    f = Figure(1000, 950, '图 16-1 受控问数链路',
               '左列是主路径：用户提出问题；模型把问题转成结构化的查询意图，只是提议；系统校验七项：指标、维度、过滤、时间、权限、代价、排序；'
               '通过后在固定快照上只读执行，权限过滤先于聚合；得到结果信封，含数值与是否抑制、口径版本、快照、时间范围、可见范围与说明。'
               '右列：指标目录与术语表为系统校验提供口径、版本和允许的维度；校验不通过时有三个出口：澄清（列出候选口径，由用户选择）、'
               '拒绝或无效、超限；数据快照经只读账户、行级策略与超时供执行使用；结果说明由模型写模板，数字由系统按结果填入，因果措辞须标为假设。',
               label='图 16-1｜受控问数链路：模型提出意图，系统校验口径与权限，数字只来自执行结果')
    LX, LW = 36, 440
    RX, RW = 540, 424
    u = f.card(LX, 84, LW, '用户：上个月表现最差的区域？', [], kind='human', h=60)
    i = f.card(LX, 184, LW, '模型：提出查询意图', ['指标说法、维度、过滤、时间、排序', '结构化输出，只是提议'], kind='model', h=96)
    v = f.card(LX, 320, LW, '系统校验（七项）',
               ['1 指标：术语唯一，或由用户选定', '2 维度：已登记、非明细、非一对多', '3 过滤：取值存在于数据中',
                '4 时间：业务时区，截至加载时刻', '5 权限：可见范围由系统注入', '6 代价：预估分组数不超上限', '7 排序：方向与返回条数'],
               kind='code', h=246, align='left')
    e = f.card(LX, 606, LW, '只读执行', ['固定快照；权限过滤先于聚合', '整数累计；比率在组内分子分母相除'], kind='external', h=96)
    r = f.card(LX, 742, LW, '结果信封', ['数值与是否抑制；口径版本、快照', '时间范围、可见范围与说明'], kind='state', h=96)
    for a, b in ((u, i), (i, v), (v, e), (e, r)):
        f.arrow((a['cx'], a['b'] + 4), (b['cx'], b['y'] - 6), style='main', towards=(b['cx'], b['cy']))

    k = f.card(RX, 184, RW, '指标目录与术语表', ['口径、版本、允许的维度', '候选多于一个时必须澄清'], kind='state', h=96)
    f.arrow((k['cx'], k['b'] + 4), (k['cx'], 344), (v['r'] + 6, 344), style='flow', towards=(v['cx'], v['cy']))
    EW, EH = 364, 68
    EX = RX + RW - EW
    exits = [('澄清，返回用户', '列出候选口径，由用户选择', 'human'),
             ('拒绝或无效', '越权、明细、一对多、取值不存在', 'risk'),
             ('超限', '分组过多：放粗粒度或缩小范围', 'risk')]
    ys = [372, 446, 520]
    for (t, line, kind), y in zip(exits, ys):
        c = f.card(EX, y, EW, t, [line], kind=kind, h=EH, align='left')
        style = 'loop' if kind == 'human' else 'fail'
        f.arrow((v['r'] + 6, c['cy']), (EX - 8, c['cy']), style=style, towards=(c['cx'], c['cy']))
        assert v['y'] < c['cy'] < v['b'], '出口箭头要从校验卡片的右边出发'
    assert ys[0] > 344 + 20, '出口卡片要避开目录箭头'

    s = f.card(RX, 606, RW, '数据快照', ['只读账户、行级策略、语句超时', '记录加载时刻与快照编号'], kind='state', h=96)
    f.arrow((s['x'] - 6, s['cy']), (e['r'] + 6, e['cy']), style='flow', towards=(e['cx'], e['cy']))
    n = f.card(RX, 742, RW, '结果说明', ['模型写模板，系统按结果填入数字', '占位符之外不出现数字', '因果措辞须标为“假设”'],
               kind='model', h=120, align='left')
    f.arrow((r['r'] + 6, r['cy']), (n['x'] - 8, r['cy']), style='main', towards=(n['cx'], n['cy']))
    assert n['y'] < r['cy'] < n['b']
    f.legend(36, 896, ['human', 'model', 'code', 'external', 'state', 'risk'])
    f.legend(36, 928, [], extra=[('main', '主路径'), ('flow', '提供口径或数据'), ('loop', '澄清后重来'), ('fail', '拒绝或超限')],
             neutral=False)
    f.save('16-question-pipeline.svg')


def evidence():
    f = Figure(1000, 716, '图 16-2 从“是什么”到“为什么”：证据分级',
               '上方是调查的四步：确认变化（同口径、同范围、数据完整），分解（按维度下钻，各部分之和等于整体，区分结构变化与组内变化），'
               '模型提出可检验的假设并写明所需数据，系统执行对比查询检验，记录支持、反驳或不足；检验后可以提出新假设，次数计入预算。'
               '下方是证据账本的三个级别：事实，即已观察到的变化，来自确认与分解；假设，因果待验证，来自模型提出且尚未检验或证据不足的假设；'
               '关联，有数据支持，来自检验，需说明控制了哪些因素。假设与关联都交给业务负责人决定行动或安排实验与核实，因果结论不由图表趋势直接得出。',
               label='图 16-2｜从“是什么”到“为什么”：假设由模型提出，证据由查询给出，因果由业务确认')
    W, Y, H = 206, 112, 130
    xs = [36, 276, 516, 756]
    steps = [('1 确认变化', ['同口径、同范围', '数据已完整加载'], 'code'),
             ('2 分解', ['按维度下钻', '各部分之和等于整体', '分开结构与组内变化'], 'code'),
             ('3 提出假设', ['可检验的说法', '写明所需数据'], 'model'),
             ('4 检验', ['执行对比查询', '记支持、反驳或不足'], 'external')]
    cards = [f.card(x, Y, W, t, l, kind=k, h=H) for x, (t, l, k) in zip(xs, steps)]
    for a, b in zip(cards, cards[1:]):
        f.arrow((a['r'] + 4, a['cy']), (b['x'] - 6, b['cy']), style='main', towards=(b['cx'], b['cy']))
    c3, c4 = cards[2], cards[3]
    f.arrow((c4['cx'], c4['y'] - 4), (c4['cx'], 82), (c3['cx'], 82), (c3['cx'], c3['y'] - 6), style='loop',
            towards=(c3['cx'], c3['cy']))
    f.pill((c3['cx'] + c4['cx']) / 2, 88, '新假设，计入预算')

    GY, GH = 318, 190
    f.group(36, GY, 928, GH, '证据账本', kind='state')
    LY, LH = GY + 36, 128
    fact = f.card(52, LY, 440, '事实：已观察到的变化', ['同口径查询的结果与分解', '附查询、指标版本与快照'], kind='state', h=LH)
    hyp = f.card(516, LY, W, '假设：因果待验证', ['未检验或证据不足', '写明验证方法'], kind='model', h=LH, dashed=True)
    rel = f.card(756, LY, W - 10, '关联：有数据支持', ['说明比较对象', '与控制了的因素'], kind='code', h=LH)
    for c, dx in zip(cards[:2], (40, 0)):
        x = c['cx'] + dx  # 第一支箭头右移，避开分组标签
        f.arrow((x, c['b'] + 4), (x, fact['y'] - 6), style='flow', towards=(x, fact['cy']))
    f.arrow((c3['cx'], c3['b'] + 4), (c3['cx'], hyp['y'] - 6), style='flow', towards=(c3['cx'], hyp['cy']))
    f.arrow((rel['cx'], c4['b'] + 4), (rel['cx'], rel['y'] - 6), style='flow', towards=(rel['cx'], rel['cy']))
    assert abs(rel['cx'] - c4['cx']) < 20

    hum = f.card(516, 556, 440, '业务负责人', ['决定行动，或安排实验与业务核实'], kind='human', h=72)
    f.arrow((hyp['cx'], hyp['b'] + 4), (hyp['cx'], hum['y'] - 6), style='main', towards=(hyp['cx'], hum['cy']))
    f.arrow((rel['cx'], rel['b'] + 4), (rel['cx'], hum['y'] - 6), style='main', towards=(rel['cx'], hum['cy']))
    risk = f.card(52, 556, 440, '图表趋势不直接写成原因', ['相关、同时发生都只是线索'], kind='risk', h=72)
    f.legend(36, 662, ['code', 'model', 'external', 'state', 'human', 'risk'])
    f.legend(36, 692, [], extra=[('main', '主路径'), ('flow', '记入账本'), ('loop', '回路')], neutral=False)
    f.save('16-evidence-levels.svg')


def acceptance():
    f = Figure(1000, 830, '图 16-3 一条问数样例的分层判定',
               '左侧是一条样例：问题、用户身份、固定快照，以及期望的结果类型、口径与数值。中间按顺序判定五层：'
               '第一层结果类型（回答、澄清、拒绝、超限）；第二层口径（指标与版本、时间范围、可见范围）；第三层数值（逐组比较，允许不同写法）；'
               '第四层披露与资源（小分组抑制、总计、分组上限）；第五层说明（数字来源、因果措辞，规则检查加评审抽查）。'
               '任一层不通过即停止，并按层记入失败类别：类型错误、口径错误、数值错误、披露或资源错误、解释越界。全部通过才记为通过。'
               '下方说明：比较执行结果，不比较 SQL 文本；分母按样例类型分别统计，应澄清或拒绝的样例单列。',
               label='图 16-3｜一条问数样例的分层判定：先看该不该回答，再看口径，最后才比数值和说明')
    sample = f.card(36, 96, 250, '样例', ['问题与用户身份', '固定快照编号', '期望：结果类型', '期望：口径与数值'],
                    kind='state', h=150, align='left')
    CX, CW = 340, 360
    FX, FW = 744, 220
    layers = [('第一层 结果类型', '回答、澄清、拒绝、超限', '类型错误'),
              ('第二层 口径', '指标与版本、时间、可见范围', '口径错误'),
              ('第三层 数值', '逐组比较，允许不同写法', '数值错误'),
              ('第四层 披露与资源', '小分组抑制、总计、分组上限', '披露或资源错误'),
              ('第五层 说明', '数字来源、因果措辞、评审抽查', '解释越界')]
    Y0, LH, GAP = 96, 84, 22
    prev = None
    for n, (t, line, fail) in enumerate(layers):
        y = Y0 + n * (LH + GAP)
        c = f.card(CX, y, CW, t, [line], kind='code', h=LH, align='left')
        fc = f.card(FX, y + 14, FW, fail, [], kind='risk', h=LH - 28, tsize=18)
        f.arrow((c['r'] + 6, c['cy']), (FX - 8, c['cy']), style='fail', towards=(fc['cx'], fc['cy']))
        if prev:
            f.arrow((prev['cx'], prev['b'] + 4), (c['cx'], c['y'] - 6), style='main', towards=(c['cx'], c['cy']))
        prev = c
    f.arrow((sample['r'] + 6, Y0 + LH / 2), (CX - 8, Y0 + LH / 2), style='main', towards=(CX + CW / 2, Y0 + LH / 2))
    ok = f.card(CX, 648, CW, '通过', [], kind='external', h=52)
    assert ok['y'] - prev['b'] > 18
    f.arrow((prev['cx'], prev['b'] + 4), (ok['cx'], ok['y'] - 6), style='ok', towards=(ok['cx'], ok['cy']))
    f.pill(prev['cx'] + 14, (prev['b'] + ok['y']) / 2 + 6, '五层都通过', anchor='start')
    note1 = f.card(36, 300, 250, '比较结果', ['不比较 SQL 文本', '等价写法同样算对'], kind='neutral', h=104, align='left')
    note2 = f.card(36, 430, 250, '分母', ['按样例类型分别统计', '应澄清、应拒绝的单列'], kind='neutral', h=104, align='left')
    assert note1['y'] > sample['b'] + 20 and note2['b'] < 640
    f.legend(36, 740, ['state', 'code', 'external', 'risk'])
    f.legend(36, 772, [], extra=[('main', '判定顺序'), ('fail', '不通过'), ('ok', '通过')], neutral=False)
    f.text(36, 806, '任一层不通过即停止判定，按该层记入失败类别', 17, '#475569')
    f.save('16-acceptance-layers.svg')


if __name__ == '__main__':
    pipeline()
    evidence()
    acceptance()
