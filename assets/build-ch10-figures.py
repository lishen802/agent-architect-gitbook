"""第 10 章插图：图 10-1 一轮循环；图 10-2 交替推进与先计划后执行；图 10-3 进展判断与系统验收。"""
from figlib import Figure, SUB, chip


def loop_anatomy():
    f = Figure(1000, 862, '图 10-1 一轮循环：提议、校验、裁决、执行、观察',
               '中间一列是一轮循环的七个步骤：检查上限、组装上下文、模型提议、系统校验、策略裁决、执行只读工具、'
               '写入观察并判断进展，之后进入下一轮。左侧是出口：上限将要用完时停止并交出观察；完成请求转入系统验收，'
               '通过则交付报告，未通过则退回为观察；写操作和模型求助停在人工关口；连续三步无进展时停止并交接。'
               '右侧虚线表示校验失败和策略拒绝都写成观察，循环继续。',
               label='图 10-1｜一轮循环：模型只提议，其余各步由运行时完成')
    X, W, H, GAP, Y0 = 330, 360, 70, 28, 96
    steps = [('检查上限', '步数、Token、时间', 'code'), ('组装上下文', '目标、观察、剩余预算', 'code'),
             ('模型提议', '工具、完成或求助', 'model'), ('系统校验', '工具、参数、取值范围', 'code'),
             ('策略裁决', '范围、写操作、重复、配额', 'code'), ('执行只读工具', '超时重试；失败也写成观察', 'external'),
             ('写入观察', '编号、状态、新增事实', 'state')]
    cs = []
    for i, (t, l, kind) in enumerate(steps):
        cs.append(f.card(X, Y0 + i * (H + GAP), W, t, [l], kind=kind, h=H, badge=i + 1, align='left', tsize=18))
    for p, q in zip(cs, cs[1:]):
        f.arrow((X + W / 2, p['b'] + 4), (X + W / 2, q['y'] - 8), style='main')
    # 左侧出口
    LX, LW = 30, 240
    e1 = f.card(LX, cs[0]['cy'] - 40, LW, '停止并交出观察', ['预算或时间将用完'], kind='risk', h=80, tsize=18)
    f.arrow((X - 4, cs[0]['cy']), (e1['r'] + 8, cs[0]['cy']), style='fail')
    e3 = f.card(LX, cs[2]['cy'] - 50, LW, '系统验收', ['通过：交付报告', '未通过：退回为观察'], kind='code', h=100, tsize=18)
    f.arrow((X - 4, cs[2]['cy']), (e3['r'] + 8, cs[2]['cy']), style='main')
    f.pill((e3['r'] + X) / 2, cs[2]['cy'] - 14, '完成')
    e5 = f.card(LX, cs[4]['cy'] - 50, LW, '人工关口', ['写操作：交出待批动作', '模型求助也在此挂起'], kind='human', h=100,
                tsize=18)
    f.arrow((X - 4, cs[4]['cy']), (e5['r'] + 8, cs[4]['cy']), style='fail')
    f.pill((e5['r'] + X) / 2, cs[4]['cy'] - 14, '写', color='#dc2626')
    e7 = f.card(LX, cs[6]['cy'] - 40, LW, '停止并交接', ['连续 3 步无进展'], kind='risk', h=80, tsize=18)
    f.arrow((X - 4, cs[6]['cy']), (e7['r'] + 8, cs[6]['cy']), style='fail')
    for a, b in ((e1, e3), (e3, e5), (e5, e7)):
        assert a['b'] + 10 < b['y'], '左侧出口重叠'
    # 右侧：失败写成观察；下一轮
    R = X + W
    in5, in4, out = cs[6]['y'] + 20, cs[6]['y'] + 40, cs[6]['y'] + 60   # 进入与离开第 7 步右边的位置
    x5, x4, xl = R + 70, R + 140, R + 230
    f.arrow((R + 4, cs[4]['cy']), (x5, cs[4]['cy']), (x5, in5), (R + 8, in5), style='fail', rounded=8,
            towards=(cs[6]['cx'], cs[6]['cy']))
    f.arrow((R + 4, cs[3]['cy']), (x4, cs[3]['cy']), (x4, in4), (R + 8, in4), style='fail', rounded=8,
            towards=(cs[6]['cx'], cs[6]['cy']))
    f.pill(R + 36, cs[4]['cy'] - 12, '拒绝', color='#dc2626')
    f.pill(R + 70, cs[3]['cy'] - 12, '无效', color='#dc2626')
    assert cs[6]['y'] < in5 < in4 < out < cs[6]['b'], '三支箭头都应落在第 7 步的右边上'
    assert x5 < x4 < xl < 990, '右侧竖线应由内向外排列且不出画布'
    f.arrow((R + 4, out), (xl, out), (xl, cs[0]['cy']), (R + 8, cs[0]['cy']), style='loop', rounded=10,
            towards=(cs[0]['cx'], cs[0]['cy']))
    f.pill(xl, (cs[0]['cy'] + out) / 2, '下一轮')
    f.legend(36, 804, ['code', 'model', 'external', 'state', 'human', 'risk'])
    f.legend(36, 834, [], extra=[('main', '处理顺序'), ('loop', '进入下一轮'), ('fail', '拦下、退出或写成观察')],
             neutral=False)
    f.save('10-loop-anatomy.svg')


def react_vs_plan():
    f = Figure(1000, 742, '图 10-2 交替推进与先计划后执行',
               '上半部分是交替推进（ReAct 式）：模型提议，工具执行，观察写回，再回到模型，直到提交完成；'
               '每一步都能利用刚得到的观察，模型调用次数随步数增加。下半部分是先计划后执行（ReWOO 式）：'
               '规划者一次写出带占位的计划，执行者按计划调用工具，互不依赖的调用可以并行，求解者汇总证据给出答案；'
               '规划时看不到观察，执行结果与计划不符时需要重新规划。',
               label='图 10-2｜交替推进与先计划后执行：观察在什么时候影响下一步')
    GY1 = 96
    f.group(24, GY1, 952, 230, '交替推进（ReAct 式）', kind='neutral', dashed=False)
    seq = [('模型', '提议 1', 'model'), ('工具', '查询 1', 'external'), ('观察', 'O1', 'state'),
           ('模型', '提议 2', 'model'), ('工具', '查询 2', 'external'), ('观察', 'O2', 'state'),
           ('模型', '完成', 'model')]
    W, GAP, X0 = 108, 26, 46
    cs = [f.card(X0 + i * (W + GAP), GY1 + 40, W, t, [l], kind=k, h=80, tsize=18) for i, (t, l, k) in enumerate(seq)]
    assert cs[-1]['r'] < 960, '序列超出分组'
    for p, q in zip(cs, cs[1:]):
        f.arrow((p['r'] + 4, p['cy']), (q['x'] - 8, q['cy']), style='main')
    f.text(46, GY1 + 162, '每次工具调用后都回到模型：下一步可以利用刚得到的观察。', 17, SUB, maxw=900)
    f.text(46, GY1 + 192, '模型调用次数随步数增加，每次都带着更长的历史。', 17, SUB, maxw=900)
    GY2 = 376
    f.group(24, GY2, 952, 282, '先计划后执行（ReWOO 式）', kind='neutral', dashed=False)
    plan = f.card(46, GY2 + 40, 200, '规划', ['一次写出计划', '#E1、#E2、#E3'], kind='model', h=150, tsize=18)
    ex = [f.card(340, GY2 + 40 + i * 52, 210, f'执行 #E{i + 1}', kind='external', h=46, tsize=18) for i in range(3)]
    solve = f.card(644, GY2 + 40, 200, '求解', ['计划与证据', '汇总为答案'], kind='model', h=150, tsize=18)
    for e in ex:
        assert plan['y'] < e['cy'] < plan['b'] and solve['y'] < e['cy'] < solve['b'], '执行卡片应与两侧卡片对齐'
        f.arrow((plan['r'] + 4, e['cy']), (e['x'] - 8, e['cy']), style='main')
        f.arrow((e['r'] + 4, e['cy']), (solve['x'] - 8, e['cy']), style='main')
    ans = chip(f, 878, solve['cy'] - 20, '答案', kind='state', w=76)
    f.arrow((solve['r'] + 4, solve['cy']), (ans['x'] - 8, solve['cy']), style='main')
    ry = plan['b'] + 34
    f.arrow((solve['cx'], solve['b'] + 4), (solve['cx'], ry), (plan['cx'], ry), (plan['cx'], plan['b'] + 8),
            style='loop', rounded=10, towards=(plan['cx'], plan['cy']))
    f.pill((plan['cx'] + solve['cx']) / 2, ry + 6, '执行结果与计划不符：重新规划')
    f.text(46, GY2 + 264, '模型只在规划和求解时调用，互不依赖的调用可以并行；规划时看不到观察。', 17, SUB, maxw=900)
    f.legend(36, 690, ['model', 'external', 'state'])
    f.legend(36, 720, [], extra=[('main', '处理顺序'), ('loop', '重新规划')], neutral=False)
    f.save('10-react-vs-plan.svg')


def progress_acceptance():
    f = Figure(1000, 900, '图 10-3 进展判断与系统验收',
               '上半部分：每一步之后检查本步观察是否新增了任务此前没有的事实；有则无进展计数清零并继续，'
               '没有则计数加一，连续三步没有进展时停止并交出观察。重复、拒绝、无效、空结果、错误和被退回的完成都不算进展。'
               '下半部分：模型提交完成请求后，系统检查四项：每条陈述有证据、证据是本次运行中成功的观察、'
               '至少有一条确认的发现或已排除的方向、任务要求的事实齐全；全部通过才交付报告。'
               '任一项未通过时把全部未通过的原因写成观察退回，循环继续；第二次退回时停止并交给人工。',
               label='图 10-3｜进展判断与系统验收：何时继续，何时停止，何时算完成')
    GY = 96
    f.group(24, GY, 952, 258, '每一步之后：进展判断', kind='state')
    obs = f.card(50, GY + 36, 190, '本步观察', ['新增了哪些事实'], kind='state', h=80, tsize=18)
    dec = f.card(300, GY + 36, 200, '有新增事实？', ['与任务已有事实比较'], kind='code', h=80, tsize=18)
    yes = f.card(600, GY + 36, 220, '计数清零', ['继续下一轮'], kind='code', h=80, tsize=18)
    inc = f.card(300, GY + 156, 200, '计数加一', ['未到 3 次：继续'], kind='code', h=80, tsize=18)
    stop = f.card(600, GY + 156, 220, '停止并交接', ['连续 3 步无进展'], kind='risk', h=80, tsize=18)
    f.arrow((obs['r'] + 4, obs['cy']), (dec['x'] - 8, dec['cy']), style='main')
    f.arrow((dec['r'] + 4, dec['cy']), (yes['x'] - 8, yes['cy']), style='main', label='是', at=(550, dec['cy'] - 12))
    f.arrow((dec['cx'], dec['b'] + 4), (inc['cx'], inc['y'] - 8), style='fail', label='否',
            at=(dec['cx'] + 24, (dec['b'] + inc['y']) / 2 + 6), anchor='start')
    f.arrow((inc['r'] + 4, inc['cy']), (stop['x'] - 8, stop['cy']), style='fail', label='第 3 次',
            at=(550, inc['cy'] - 12))
    f.text(40, GY + 292, '不算进展：重复执行、被拒绝、校验失败、空结果、工具错误、完成被退回。', 17, SUB, maxw=920)
    GY2 = 450
    f.group(24, GY2, 952, 360, '收到完成请求：系统验收', kind='code')
    CY = GY2 + 40
    req = f.card(36, CY, 108, '完成请求', ['陈述带证据'], kind='model', h=80, tsize=18, pad=10)
    checks = [('1 每条有证据', '无证据不接受'), ('2 证据成功', '本次成功的观察'),
              ('3 有确认结论', '发现或已排除'), ('4 事实齐全', '任务要求的三项')]
    CW, CG, CX0 = 145, 30, 172
    cc = [f.card(CX0 + i * (CW + CG), CY, CW, t, [l], kind='code', h=80, tsize=18, pad=12)
          for i, (t, l) in enumerate(checks)]
    f.arrow((req['r'] + 4, req['cy']), (cc[0]['x'] - 8, req['cy']), style='main')
    for p, q in zip(cc, cc[1:]):
        f.arrow((p['r'] + 4, p['cy']), (q['x'] - 8, q['cy']), style='main')
    ok = chip(f, 874, cc[-1]['cy'] - 20, '交付报告', kind='human', w=92)
    f.arrow((cc[-1]['r'] + 4, cc[-1]['cy']), (ok['x'] - 8, cc[-1]['cy']), style='main', towards=(ok['cx'], ok['cy']))
    assert ok['r'] < 970, '“交付报告”超出分组'
    back = f.card(cc[0]['x'], cc[0]['b'] + 64, cc[-1]['r'] - cc[0]['x'], '退回：未通过的原因写成观察，循环继续',
                  kind='risk', h=56, tsize=18)
    for c in cc:
        f.arrow((c['cx'], c['b'] + 4), (c['cx'], back['y'] - 8), style='fail')
    f.pill(cc[0]['cx'] + 22, cc[0]['b'] + 34, '否', color='#dc2626', anchor='start')
    end = f.card(cc[2]['x'], back['b'] + 50, cc[-1]['r'] - cc[2]['x'], '第 2 次退回：停止，交给人工', kind='risk',
                 h=56, tsize=18)
    f.arrow((end['cx'], back['b'] + 4), (end['cx'], end['y'] - 8), style='fail')
    assert end['b'] + 10 < GY2 + 360, '验收分组高度不足'
    f.text(40, end['cy'] + 6, '程序检查是必要条件；', 17, SUB)
    f.text(40, end['cy'] + 32, '陈述是否成立仍需语义判定。', 17, SUB)
    f.legend(36, 846, ['model', 'code', 'state', 'human', 'risk'])
    f.legend(36, 876, [], extra=[('main', '处理顺序'), ('fail', '否：计数或退回')], neutral=False)
    f.save('10-progress-acceptance.svg')


if __name__ == '__main__':
    loop_anatomy()
    react_vs_plan()
    progress_acceptance()
