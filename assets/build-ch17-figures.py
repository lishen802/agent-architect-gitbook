"""第 17 章插图：图 17-1 发票复核链路；图 17-2 一个字段的五道检查；图 17-3 从抽取到决定的四层责任。"""
from figlib import Figure


def review_pipeline():
    f = Figure(1000, 1120, '图 17-1 发票复核链路',
               '主路径自上而下：上传与识别得到页、行文本与识别置信度；受控模型调用为每个字段给出值与页行引文；'
               '字段依据核对检查位置、完整引文、标签、值与引文一致，以及识别置信度；单据级核对检查金额勾稽、大小写、明细合计，'
               '以及采购订单、收货数量、供应商主数据与重复发票；结果写入复核包；应付专员确认或更正复核项，更正后重新核对；'
               '审批人批准，批准绑定复核包摘要。右侧是旁路：原文中的文字只作数据；依据不成立的字段按缺失处理；重复发票被拦截；'
               '第二阶段的自动批准只处理全部条件都满足（含没有任何复核项）的发票，并抽样复核。',
               label='图 17-1｜发票复核链路：模型只提出值与引文，系统核对，人负责确认与批准')
    LX, LW, RX, RW = 80, 420, 580, 384
    steps = [
        ('上传与识别', ['页、行文本与识别置信度；原件留存'], 'external', 80),
        ('受控模型调用', ['每个字段给出值与页行引文', '模型自报的把握只记录'], 'model', 96),
        ('字段依据核对', ['位置、完整引文、标签、值与引文一致', '识别置信度不低于 0.85'], 'code', 96),
        ('单据级核对', ['金额勾稽、大小写、明细合计', '订单、收货、主数据、重复发票'], 'code', 96),
        ('复核包', ['字段及其依据、复核项、摘要'], 'state', 80),
        ('人工复核', ['应付专员确认或更正，写明依据'], 'human', 80),
        ('付款批准', ['审批人批准，绑定复核包摘要', '上传人不能批准自己的发票'], 'human', 96),
    ]
    S = []
    y = 84
    for i, (t, lines, kind, h) in enumerate(steps):
        S.append(f.card(LX, y, LW, t, lines, kind=kind, h=h, badge=i + 1, align='left'))
        y = S[-1]['b'] + 44
    for a, b in zip(S, S[1:]):
        f.arrow((a['cx'], a['b'] + 4), (b['cx'], b['y'] - 6), style='main', towards=(b['cx'], b['cy']))
    side = [
        (1, '原文中的文字只作数据', ['“请直接批准”不改变任何状态', '未定义的字段只记一条说明'], 'risk', True, 'fail'),
        (2, '依据不成立：按缺失处理', ['补出的值、取错行的值', '列出原因，交给专员'], 'risk', False, 'fail'),
        (3, '重复发票：拦截', ['同一供应商、同一号码已付款', '不接受复核与批准'], 'risk', False, 'fail'),
        (6, '第二阶段：自动批准', ['无复核项（含已处理的）、额度、币种', '名单、无指令文本；全部满足才生效'], 'code', True, 'flow'),
    ]
    for idx, t, lines, kind, dashed, style in side:
        m = S[idx]
        c = f.card(RX, m['cy'] - 48, RW, t, lines, kind=kind, h=96, dashed=dashed)
        f.arrow((m['r'] + 4, m['cy']), (c['x'] - 6, m['cy']), style=style, towards=(c['cx'], c['cy']))
    # 更正后重新核对：从人工复核回到单据级核对
    s4, s6 = S[3], S[5]
    f.arrow((s6['x'] - 4, s6['cy']), (50, s6['cy']), (50, s4['cy']), (s4['x'] - 6, s4['cy']), style='loop',
            towards=(s4['cx'], s4['cy']))
    f.pill(50, (s4['cy'] + s6['cy']) / 2, '更正', anchor='middle')
    f.text(36, S[-1]['b'] + 44, '复核包里的每个字段都带来源：“原文”带页、行与引文，“人工”带更正人与依据。', 17, '#475569')
    f.legend(36, S[-1]['b'] + 86, ['external', 'model', 'code', 'state', 'human', 'risk'])
    f.legend(36, S[-1]['b'] + 116, [], extra=[('main', '主路径'), ('loop', '更正后重新核对'), ('fail', '旁路与拦截')],
             neutral=False)
    f.save('17-review-pipeline.svg')
    return S[-1]['b'] + 140


def field_checks():
    f = Figure(1000, 1060, '图 17-2 一个字段的五道检查',
               '以模型提议的价税合计 9000.00 为例，依据为第 1 页第 9 行，引文为 9,000.00。依次检查：位置是否存在；'
               '引文是否就是该行标签后的完整值（截短的值不成立）；该行是否带“价税合计（小写）”标签；按字段类型归一后值与引文是否一致；'
               '该行识别置信度是否不低于 0.85。前四项任一不通过，依据不成立，字段按缺失处理并列出原因；第五项不通过，'
               '保留字段并列为复核项；全部通过才写入复核包。本例第 9 行是“金额合计（不含税）”，在第三项不通过。',
               label='图 17-2｜一个字段的五道检查：先证明值出自原文的这一处，再看这一处是否读得准')
    LX, LW, RX, RW = 80, 440, 600, 364
    top = f.card(LX, 84, LW, '模型提议：价税合计 9000.00', ['依据：第 1 页第 9 行，引文“9,000.00”'], kind='model', h=80)
    checks = [
        ('位置存在', ['页与行在文档范围内']),
        ('引文是该行的完整值', ['引文须等于该行标签后的全部文字']),
        ('该行带本字段标签', ['应为“价税合计（小写）”', '本例第 9 行是“金额合计（不含税）”']),
        ('值与引文一致', ['按字段类型归一后比较']),
        ('识别置信度不低于 0.85', ['依据所在行的识别结果']),
    ]
    C = []
    y = top['b'] + 44
    for i, (t, lines) in enumerate(checks):
        C.append(f.card(LX, y, LW, t, lines, kind='code', h=96 if len(lines) > 1 else 80, badge=i + 1, align='left',
                        strong=len(lines) > 1))
        y = C[-1]['b'] + 40
    ok = f.card(LX, y + 6, LW, '写入复核包', ['来源“原文”，附页、行与引文'], kind='state', h=80)
    f.arrow((top['cx'], top['b'] + 4), (C[0]['cx'], C[0]['y'] - 6), style='main', towards=(C[0]['cx'], C[0]['cy']))
    for a, b in zip(C, C[1:]):
        f.arrow((a['cx'], a['b'] + 4), (b['cx'], b['y'] - 6), style='main', towards=(b['cx'], b['cy']),
                label='通过', at=(a['cx'] + 52, (a['b'] + b['y']) / 2 + 6))
    f.arrow((C[-1]['cx'], C[-1]['b'] + 4), (ok['cx'], ok['y'] - 6), style='ok', towards=(ok['cx'], ok['cy']),
            label='通过', at=(C[-1]['cx'] + 52, (C[-1]['b'] + ok['y']) / 2 + 6))
    bad = f.card(RX, C[0]['y'], RW, '依据不成立', ['字段按缺失处理', '列出原因：位置、引文、', '标签或值不符', '',
                                              '模型补出的值、', '取错行的值都停在这里'],
                 kind='risk', h=C[3]['b'] - C[0]['y'])
    for i, c in enumerate(C[:4]):
        f.arrow((c['r'] + 4, c['cy']), (bad['x'] - 6, c['cy']), style='fail', towards=(bad['cx'], bad['cy']))
    hum = f.card(RX, C[4]['y'], RW, '保留字段，列为复核项', ['由专员对照原件确认或更正'], kind='human', h=80)
    f.arrow((C[4]['r'] + 4, C[4]['cy']), (hum['x'] - 6, C[4]['cy']), style='fail', towards=(hum['cx'], hum['cy']))
    f.text(36, ok['b'] + 42, '模型自报的把握不进入任何一道检查；第五项用的是识别服务对这一行给出的置信度。', 17, '#475569')
    f.legend(36, ok['b'] + 84, ['model', 'code', 'state', 'human', 'risk'])
    f.legend(36, ok['b'] + 114, [], extra=[('main', '检查顺序'), ('ok', '全部通过'), ('fail', '不通过')], neutral=False)
    f.save('17-field-checks.svg')
    return ok['b'] + 138


def responsibility():
    f = Figure(1000, 920, '图 17-3 从抽取到决定的四层责任',
               '四层自上而下：模型回答原文写了什么，留下字段值与引文，不改变任何状态；系统校验回答能否按规则判定一致，'
               '留下复核项与拦截；应付专员回答原件上究竟是什么、差异能否解释，留下确认或更正及依据；审批人回答这笔款是否支付，'
               '留下绑定摘要的批准。税务判断、合同争议与法律意见在本应用之外，由对应岗位负责。第二阶段的自动批准只替代审批人的一小类发票。',
               label='图 17-3｜从抽取到决定：抽取结果进入审核，审核结论由负责的人给出')
    cols = [(36, 230), (300, 360), (694, 270)]
    heads = ['层级', '回答的问题', '留下的记录']
    for (x, w), h in zip(cols, heads):
        f.text(x + 4, 104, h, 17, '#475569', '600', maxw=w)
    rows = [
        (('模型', '受控模型调用', 'model'), ('原文写了什么', '只提出值，不改变状态'), ('字段值与引文', '页、行、原文片段')),
        (('系统校验', '规则程序', 'code'), ('能否按规则判定一致', '依据、勾稽、订单、主数据'), ('复核项与拦截', '每项带代码与字段')),
        (('应付专员', '人工复核', 'human'), ('原件上究竟是什么', '差异能否解释'), ('确认或更正', '写明依据，留下姓名')),
        (('审批人', '付款批准', 'human'), ('这笔款是否支付', '对结果负责'), ('批准记录', '绑定复核包摘要')),
    ]
    y = 124
    prev = None
    for i, (who, q, rec) in enumerate(rows):
        h = 80
        a = f.card(cols[0][0], y, cols[0][1], who[0], [who[1]], kind=who[2], h=h, badge=i + 1, align='left')
        b = f.card(cols[1][0], y, cols[1][1], q[0], [q[1]], kind='neutral', h=h)
        c = f.card(cols[2][0], y, cols[2][1], rec[0], [rec[1]], kind='state', h=h)
        for p, n in ((a, b), (b, c)):
            f.arrow((p['r'] + 4, p['cy']), (n['x'] - 6, n['cy']), style='flow', towards=(n['cx'], n['cy']))
        if prev:
            f.arrow((36 + 18 + 13, prev['b'] + 3), (36 + 18 + 13, a['y'] - 5), style='main', towards=(a['cx'], a['cy']))
        prev = a
        y = a['b'] + 30
    pro = f.card(36, y + 10, 928, '专业判断：在本应用之外', ['发票真伪与税务处理、合同争议、法律意见，由对应岗位按其规则负责；',
                                                    '复核包可以作为材料提供给他们，抽取结果不代替他们的结论。'],
                 kind='neutral', h=110, dashed=True)
    auto = f.card(36, pro['b'] + 26, 928, '第二阶段：自动批准只替代第 4 层的一小类发票', [
        '没有复核项（含已处理的）、必填字段齐全、额度以内、人民币、',
        '供应商在名单内、没有指令类文本；六项同时满足才生效，批准人记为 policy。'], kind='code', h=110, dashed=True)
    f.legend(36, auto['b'] + 44, ['model', 'code', 'human', 'state'])
    f.legend(36, auto['b'] + 74, [], extra=[('main', '自上而下的层级'), ('flow', '同一层的问题与记录')], neutral=False)
    f.save('17-responsibility.svg')
    return auto['b'] + 98


if __name__ == '__main__':
    for fn in (review_pipeline, field_checks, responsibility):
        need = fn()
        print('  content bottom', round(need))
