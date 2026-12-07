"""第 15 章插图：图 15-1 入口与控制方式分开选择；图 15-2 提交边界；图 15-3 结果不明时的对账。"""
from figlib import Figure, text_width


def entry_and_control():
    f = Figure(1000, 916, '图 15-1 入口与控制方式分开选择',
               '采购任务的五个环节逐行列出入口、控制方式与交付物。理解请求的入口是用户消息，由受控模型调用抽取字段；'
               '查询库存与预算走内部接口，由规则程序读数比较；读取供应商商品页经浏览器只读观察，按精确商品标识定位；'
               '草稿与审批在本应用内完成，由人工批准绑定草稿版本；正式提交经预算接口预占、浏览器提交，由预定义工作流先写记录再核验。'
               '受约束的智能体第一版暂不采用，门户版面多变时可局部用于只读观察。',
               label='图 15-1｜入口与控制方式分开选择：入口回答从哪里读写，控制方式回答谁决定下一步')
    cols = [(36, 250), (310, 210), (544, 210), (778, 186)]
    heads = ['环节', '入口：从哪里读写', '控制方式：谁决定下一步', '交付物']
    for (x, w), h in zip(cols, heads):
        f.text(x + 4, 104, h, 17, '#475569', '600', maxw=w)
    rows = [
        (('理解请求', '规格、数量、项目'), ('用户消息', '自然语言，可能含糊', 'human', False),
         ('受控模型调用', '只抽取字段', 'model'), ('结构化提议', '待系统校验')),
        (('查询库存与预算', '只读，不留外部效果'), ('内部 API', '库存、预算余额', 'external', False),
         ('规则程序', '读数与比较', 'code'), ('价格与余额', '带查询时间')),
        (('读取供应商商品页', '只读观察'), ('浏览器', '供应商门户商品页', 'external', True),
         ('规则程序', '按精确商品标识', 'code'), ('观察记录', '价格、库存、页面')),
        (('草稿与审批', '金额决定审批人'), ('本应用', '草稿与批准记录', 'state', False),
         ('人工批准', '绑定草稿版本', 'human'), ('绑定的批准', '版本、摘要、期限')),
        (('正式提交并核对', '外部效果从这里开始'), ('API + 浏览器', '预算预占、门户提交', 'external', True),
         ('预定义工作流', '先写记录，后核验', 'code'), ('订单号', '或进入对账')),
    ]
    y = 124
    prev = None
    for i, (step, entry, ctrl, out) in enumerate(rows):
        h = 80
        s = f.card(cols[0][0], y, cols[0][1], step[0], [step[1]], kind='neutral', h=h, badge=i + 1, align='left')
        e = f.card(cols[1][0], y, cols[1][1], entry[0], [entry[1]], kind=entry[2], h=h, dashed=entry[3])
        c = f.card(cols[2][0], y, cols[2][1], ctrl[0], [ctrl[1]], kind=ctrl[2], h=h)
        o = f.card(cols[3][0], y, cols[3][1], out[0], [out[1]], kind='state', h=h)
        for a, b in ((s, e), (e, c), (c, o)):
            f.arrow((a['r'] + 4, a['cy']), (b['x'] - 6, b['cy']), style='flow', towards=(b['cx'], b['cy']))
        if prev:
            f.arrow((36 + 18 + 13, prev['b'] + 3), (36 + 18 + 13, s['y'] - 5), style='main', towards=(s['cx'], s['cy']))
        prev = s
        y = s['b'] + 28
    note = f.card(36, y + 14, 928, '受约束的智能体：第一版暂不采用', [
        '门户版面多变、需要探索式定位时，可在第 3 行的只读观察里局部引入；',
        '第 5 行的正式提交保持预定义工作流，由系统决定何时提交、何时停下。'],
        kind='model', h=110, dashed=True)
    f.text(36, note['b'] + 36, '虚线边框的入口经过浏览器：页面可以操作只说明能够提交，业务结果要回到业务记录核对。', 17, '#475569')
    f.legend(36, note['b'] + 76, ['human', 'model', 'code', 'external', 'state'])
    f.legend(36, note['b'] + 106, [], extra=[('main', '环节顺序'), ('flow', '同一环节的选择')], neutral=False)
    f.save('15-entry-and-control.svg')


def submit_boundary():
    f = Figure(1000, 1010, '图 15-2 提交边界',
               '主路径自上而下：批准记录绑定草稿版本、内容摘要与有效期；执行前复核；预算接口以操作号为幂等键预占；'
               '写入“提交中”；浏览器提交只填商品、数量、地址与操作号；按操作号在订单列表核验；完成并记录订单号。'
               '写入“提交中”到核验这一段是提交边界，外部效果可能已经发生。右侧是离开主路径的出口：复核不通过需重新批准；'
               '会话失效转人工，登录者与申请人不符则拒绝；门户明确拒绝时失败并释放预占；超时或只有页面提示进入结果不明，按图 15-3 对账；'
               '重复订单、字段不一致、访问验证转人工。',
               label='图 15-2｜提交边界：外部效果开始之前先落记录，之后只认业务记录')
    LX, LW, RX, RW = 80, 400, 580, 384
    steps = [
        ('批准记录', ['绑定草稿版本、内容摘要与有效期'], 'human', 80, 84),
        ('执行前复核', ['摘要一致、未过期、会话属于申请人', '库存足够、价格与批准时一致'], 'code', 96, 196),
        ('预算预占（内部接口）', ['幂等键取操作号，重试不重复扣减'], 'external', 80, 324),
        ('写入“提交中”', ['先落盘，再发出提交请求'], 'state', 80, 460),
        ('浏览器提交（供应商门户）', ['只填商品、数量、地址与操作号'], 'external', 96, 572),
        ('按操作号核验', ['在订单列表查到唯一且一致的订单'], 'code', 80, 700),
        ('完成', ['记录门户订单号'], 'state', 80, 836),
    ]
    f.group(60, 436, 440, 368, '提交边界', kind='risk')
    S = []
    for i, (t, lines, kind, h, y) in enumerate(steps):
        S.append(f.card(LX, y, LW, t, lines, kind=kind, h=h, badge=i + 1, align='left'))
    for a, b in zip(S, S[1:]):
        f.arrow((a['cx'], a['b'] + 4), (b['cx'], b['y'] - 6), style='main' if b is not S[-1] else 'ok',
                towards=(b['cx'], b['cy']))
    # 执行前复核的两个出口
    re = f.card(RX, S[1]['y'] - 8, RW, '需重新批准', ['摘要不符、批准过期或价格变化'], kind='risk', h=80)
    f.arrow((S[1]['r'] + 4, re['cy']), (re['x'] - 6, re['cy']), style='fail', towards=(re['cx'], re['cy']))
    hu1 = f.card(RX, S[2]['y'], RW, '转人工或拒绝', ['会话失效：转人工重新登录', '登录者与申请人不符：拒绝'], kind='human', h=96)
    y0 = S[1]['b'] - 16
    f.arrow((S[1]['r'] + 4, y0), (530, y0), (530, hu1['cy']), (hu1['x'] - 6, hu1['cy']), style='fail',
            towards=(hu1['cx'], hu1['cy']))
    assert re['b'] < y0 - 4 and hu1['y'] > y0 + 4, '复核出口与卡片重叠'
    # 浏览器提交的三个出口
    fail = f.card(RX, S[3]['y'], RW, '失败：释放预占', ['门户明确拒绝；释放是新的业务动作'], kind='risk', h=80)
    unk = f.card(RX, S[4]['y'], RW, '结果不明', ['超时，或只有页面提示', '按图 15-3 对账，不直接重来'], kind='risk', h=96)
    hu2 = f.card(RX, S[5]['y'], RW, '转人工', ['会话失效、访问验证', '重复订单或字段不一致'], kind='human', h=96)
    s5 = S[4]
    f.arrow((s5['r'] + 4, s5['y'] + 16), (520, s5['y'] + 16), (520, fail['cy']), (fail['x'] - 6, fail['cy']),
            style='fail', towards=(fail['cx'], fail['cy']))
    f.arrow((s5['r'] + 4, unk['cy']), (unk['x'] - 6, unk['cy']), style='fail', towards=(unk['cx'], unk['cy']))
    f.arrow((s5['r'] + 4, s5['b'] - 14), (540, s5['b'] - 14), (540, hu2['y'] + 24), (hu2['x'] - 6, hu2['y'] + 24),
            style='fail', towards=(hu2['cx'], hu2['cy']))
    f.arrow((S[5]['r'] + 4, hu2['y'] + 64), (hu2['x'] - 6, hu2['y'] + 64), style='fail', towards=(hu2['cx'], hu2['cy']))
    assert S[5]['y'] < hu2['y'] + 64 < S[5]['b'], '核验出口应从核验卡片引出'
    assert s5['y'] + 16 < unk['cy'] < s5['b'] - 14
    f.legend(36, 956, ['human', 'code', 'external', 'state', 'risk'])
    f.legend(36, 986, [], extra=[('main', '主路径'), ('ok', '核验通过'), ('fail', '离开主路径')], neutral=False)
    f.save('15-submit-boundary.svg')


def reconcile():
    f = Figure(1000, 1000, '图 15-3 结果不明时的对账',
               '结果不明来自提交超时、只有页面提示，或恢复时任务停在“提交中”。先按操作号查询订单列表：查到唯一且字段一致的订单即完成；'
               '多笔或字段不一致转人工。查不到时，若仍在查询窗口内就等待后再查；过了窗口且提交次数未到上限，'
               '用同一操作号重试一次，再回到查询；到达上限转人工。查询窗口是对门户可见延迟的假设。',
               label='图 15-3｜结果不明时的对账：先查业务记录，窗口过后才按同一操作号重试')
    LX, LW, RX, RW = 80, 400, 580, 384
    m1 = f.card(LX, 84, LW, '结果不明', ['提交超时、页面只有提示', '或恢复时任务停在“提交中”'], kind='risk', h=96)
    m2 = f.card(LX, 220, LW, '按操作号查询订单列表', ['只认业务记录，不认页面提示'], kind='code', h=80)
    m3 = f.card(LX, 340, LW, '查到订单，逐项比对', ['商品、数量、收货地址、金额', '多于一笔视为重复'], kind='code', h=112)
    m4 = f.card(LX, 504, LW, '查不到：过了查询窗口吗？', ['窗口之内只等待后再查，不重试'], kind='code', h=96)
    m5 = f.card(LX, 640, LW, '提交次数未到上限吗？', ['本例上限为两次'], kind='code', h=80)
    m6 = f.card(LX, 760, LW, '用同一操作号重试一次', ['先写“提交中”，再提交', '预算预占沿用同一幂等键'], kind='external', h=96)
    for a, b in ((m1, m2), (m2, m3)):
        f.arrow((a['cx'], a['b'] + 4), (b['cx'], b['y'] - 6), style='main', towards=(b['cx'], b['cy']))
    f.arrow((m3['cx'], m3['b'] + 4), (m4['cx'], m4['y'] - 6), style='main', towards=(m4['cx'], m4['cy']),
            label='零笔', at=(m3['cx'] + 52, (m3['b'] + m4['y']) / 2 + 6))
    f.arrow((m4['cx'], m4['b'] + 4), (m5['cx'], m5['y'] - 6), style='main', towards=(m5['cx'], m5['cy']),
            label='已过', at=(m4['cx'] + 52, (m4['b'] + m5['y']) / 2 + 6))
    f.arrow((m5['cx'], m5['b'] + 4), (m6['cx'], m6['y'] - 6), style='main', towards=(m6['cx'], m6['cy']),
            label='未到', at=(m5['cx'] + 52, (m5['b'] + m6['y']) / 2 + 6))
    # 两条回到查询的回路：窗口内（内侧通道）与重试之后（外侧通道）
    f.arrow((m4['x'] - 4, m4['cy']), (58, m4['cy']), (58, m2['cy'] + 14), (m2['x'] - 6, m2['cy'] + 14), style='loop',
            towards=(m2['cx'], m2['cy']))
    f.arrow((m6['x'] - 4, m6['cy']), (38, m6['cy']), (38, m2['cy'] - 14), (m2['x'] - 6, m2['cy'] - 14), style='loop',
            towards=(m2['cx'], m2['cy']))
    done = f.card(RX, m3['y'], RW, '完成', ['唯一且四个字段一致，记录订单号'], kind='state', h=72)
    f.arrow((m3['r'] + 4, done['cy']), (done['x'] - 6, done['cy']), style='ok', towards=(done['cx'], done['cy']))
    hum = f.card(RX, m4['y'], RW, '转人工', ['多笔订单或字段不一致', '重试之后仍查不到', '附操作号、查询记录与截图'], kind='human',
                 h=m5['b'] - m4['y'])
    y2 = m3['y'] + 96
    f.arrow((m3['r'] + 4, y2), (hum['cx'], y2), (hum['cx'], hum['y'] - 6), style='fail', towards=(hum['cx'], hum['cy']),
            label='多笔或不一致', at=(hum['cx'] - 120, y2 + 6))
    assert done['b'] + 8 < y2 + 6 - 17, '标签与完成卡片重叠'
    f.arrow((m5['r'] + 4, m5['cy']), (hum['x'] - 6, m5['cy']), style='fail', towards=(hum['cx'], hum['cy']),
            label='已到', at=((m5['r'] + hum['x']) / 2, m5['cy'] - 12))
    assert hum['y'] < m5['cy'] < hum['b']
    f.text(36, 900, '查询窗口取供应商确认的最长可见延迟；延迟超出窗口时，重试会造成重复订单，由下一次核验发现并转人工。', 17, '#475569')
    f.legend(36, 942, ['human', 'code', 'external', 'state', 'risk'])
    f.legend(36, 972, [], extra=[('main', '判断顺序'), ('ok', '完成'), ('loop', '回到查询'), ('fail', '转人工')],
             neutral=False)
    f.save('15-reconcile.svg')


if __name__ == '__main__':
    entry_and_control()
    submit_boundary()
    reconcile()
